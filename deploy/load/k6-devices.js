// Device gateway load test: many screens holding protocol v1 sockets,
// through a rolling restart of the gateway.
//
// Each simulated screen has its own P-256 key (WebCrypto), proves it in the
// challenge/hello handshake exactly as nexiqd does, enrolls (TOFU), receives
// its pairing code and then sits on the socket sending metrics, like an
// unclaimed screen in the field. When a gateway drains it follows `goaway`
// (reconnecting after the delay it is given, to the next URL in the list);
// when a socket drops without one it backs off like the daemon.
//
//   k6 run -e NEXIQ_URLS=wss://devices.nexiq-staging.app/v1/connect \
//          -e DEVICES=10000 -e RAMP=10m -e HOLD=30m deploy/load/k6-devices.js
//
// See deploy/load/README.md for the knobs, the thresholds and cleanup.

import { check } from "k6";
import encoding from "k6/encoding";
import exec from "k6/execution";
import { Counter, Trend } from "k6/metrics";
import { WebSocket } from "k6/websockets";

const URLS = (__ENV.NEXIQ_URLS || "ws://127.0.0.1:8787/v1/connect")
  .split(",")
  .map((u) => u.trim())
  .filter(Boolean);
const DEVICES = int(__ENV.DEVICES, 100);
const PER_VU = int(__ENV.DEVICES_PER_VU, 50);
const RAMP_MS = duration(__ENV.RAMP || "1m");
const HOLD_MS = duration(__ENV.HOLD || "5m");
const METRICS_MS = duration(__ENV.METRICS_EVERY || "60s");
const MAX_BACKOFF_MS = duration(__ENV.MAX_BACKOFF || "30s");
const RUN = __ENV.RUN_ID || Date.now().toString(36);
// A reconnect storm: STORM_AT after the ramp, every screen drops its socket
// at once (an edge or network outage, as the gateway sees it) and comes
// back within STORM_SPREAD. Off when STORM_AT is unset.
const STORM_AT_MS = __ENV.STORM_AT ? duration(__ENV.STORM_AT) : 0;
const STORM_SPREAD_MS = duration(__ENV.STORM_SPREAD || "30s");
const VUS = Math.ceil(DEVICES / PER_VU);

export const options = {
  scenarios: {
    screens: {
      executor: "per-vu-iterations",
      vus: VUS,
      iterations: 1,
      maxDuration: `${Math.ceil((RAMP_MS + HOLD_MS) / 1000) + 120}s`,
      gracefulStop: "60s",
    },
  },
  thresholds: {
    // Every screen got in at least once.
    checks: ["rate==1"],
    // Handshake: socket open → welcome.
    nexiq_handshake_ms: ["p(95)<2000"],
    // A screen that lost its socket is back (on another replica) soon after
    // it tries again: from its first retry, which waits out the goaway delay
    // or a backoff, to the welcome.
    nexiq_reconnect_ms: ["p(95)<10000"],
    // Nobody is refused: 4401 (bad proof), 4403 (retired), 4426 (protocol).
    nexiq_refused: ["count==0"],
    // Sockets that died without a goaway (a crash, not a drain): at most 1%.
    nexiq_dropped: [`count<=${Math.max(1, Math.floor(DEVICES / 100))}`],
  },
  summaryTrendStats: ["min", "med", "p(95)", "p(99)", "max"],
};

const handshake = new Trend("nexiq_handshake_ms", true);
const reconnect = new Trend("nexiq_reconnect_ms", true);
const goawayDelay = new Trend("nexiq_goaway_delay_ms", true);
const welcomes = new Counter("nexiq_welcomes");
const pairingCodes = new Counter("nexiq_pairing_codes");
const goaways = new Counter("nexiq_goaways");
const refused = new Counter("nexiq_refused");
const dropped = new Counter("nexiq_dropped");
const serverErrors = new Counter("nexiq_server_errors");
const stormDrops = new Counter("nexiq_storm_drops");

export default async function () {
  const vu = exec.vu.idInTest - 1;
  const first = vu * PER_VU;
  const count = Math.min(PER_VU, DEVICES - first);
  const deadline = Date.now() + RAMP_MS + HOLD_MS;
  const screens = [];
  for (let i = 0; i < count; i++) {
    const n = first + i;
    const s = new Screen(n, await identity(), deadline);
    screens.push(s);
    // Spread first connections evenly over the ramp.
    setTimeout(() => s.connect(), Math.floor((RAMP_MS * n) / DEVICES));
    if (STORM_AT_MS) setTimeout(() => s.storm(), RAMP_MS + STORM_AT_MS);
  }
  // Report once everything is done: the event loop keeps the iteration
  // alive while sockets or timers are pending.
  setTimeout(
    () => {
      for (const s of screens) check(s, { "screen was welcomed": (x) => x.welcomed > 0 });
    },
    deadline - Date.now() + 5000,
  );
}

class Screen {
  constructor(n, id, deadline) {
    this.n = n;
    this.id = id;
    this.deadline = deadline;
    this.bootID = `k6-${RUN}-${n}`;
    this.url = n % URLS.length;
    this.welcomed = 0;
    this.attempt = 0;
    this.retryFrom = 0;
    this.ws = null;
    this.metrics = null;
    this.storming = false;
  }

  /** Drops the socket, as an outage would, and comes back within the spread. */
  storm() {
    if (!this.ws || Date.now() >= this.deadline) return;
    this.storming = true;
    stormDrops.add(1);
    this.ws.close();
  }

  connect() {
    if (Date.now() >= this.deadline) return;
    const url = URLS[this.url % URLS.length];
    const host = url
      .replace(/^wss?:\/\//, "")
      .split("/")[0]
      .toLowerCase();
    const opened = Date.now();
    let draining = false;
    const ws = new WebSocket(url, ["nexiq.v1"]);
    this.ws = ws;

    ws.onmessage = async (e) => {
      const env = JSON.parse(e.data);
      switch (env.type) {
        case "challenge": {
          const nonce = new Uint8Array(encoding.b64decode(env.payload.nonce, "rawurl"));
          const sig = await sign(this.id.key, helloPreimage(nonce, this.id.deviceID, host));
          send(ws, "hello", {
            device_id: this.id.deviceID,
            public_key: this.id.publicKey,
            sig,
            boot_id: this.bootID,
            serial: `K6-${RUN}-${this.n}`.slice(0, 64),
            board: "k6-load",
            versions: { os: "k6", daemon: "k6", player: "k6", proto: 1 },
            capabilities: [],
            manifest_version: 0,
            pop_acked_seq: 0,
          });
          break;
        }
        case "welcome":
          handshake.add(Date.now() - opened);
          welcomes.add(1);
          this.welcomed++;
          this.attempt = 0;
          if (this.retryFrom) reconnect.add(Date.now() - this.retryFrom);
          this.retryFrom = 0;
          this.startMetrics(ws);
          break;
        case "pairing_code":
          pairingCodes.add(1);
          break;
        case "goaway":
          goaways.add(1);
          draining = true;
          this.stopMetrics();
          ws.close();
          // Like the daemon: wait what we are told, then try another replica.
          this.retryAfter(env.payload.reconnect_after_ms || 1000);
          goawayDelay.add(env.payload.reconnect_after_ms || 1000);
          break;
        case "error":
          serverErrors.add(1, { code: String(env.payload.code) });
          break;
      }
    };

    ws.onclose = (e) => {
      this.stopMetrics();
      const code = e && typeof e.code === "number" ? e.code : 0;
      if (code === 4401 || code === 4403 || code === 4426) refused.add(1, { code: String(code) });
      if (draining || Date.now() >= this.deadline) return;
      if (this.storming) {
        this.storming = false;
        this.attempt = 0;
        this.retryAfter(Math.floor(Math.random() * STORM_SPREAD_MS));
        return;
      }
      if (code !== 4409) dropped.add(1, { code: String(code) });
      // Jittered exponential backoff, as nexiqd (capped lower for a test).
      const base = Math.min(MAX_BACKOFF_MS, 1000 * 2 ** this.attempt++);
      this.retryAfter(Math.floor(base / 2 + (Math.random() * base) / 2));
    };

    ws.onerror = () => {}; // onclose follows and decides what to do

    // The test's end: leave cleanly.
    setTimeout(
      () => {
        draining = true;
        this.stopMetrics();
        if (this.ws === ws) ws.close();
      },
      Math.max(0, this.deadline - Date.now()),
    );
  }

  /** Tries again after ms, on the next URL (another replica, behind a balancer). */
  retryAfter(ms) {
    if (!this.retryFrom) this.retryFrom = Date.now() + ms;
    this.url++;
    setTimeout(() => this.connect(), ms);
  }

  startMetrics(ws) {
    this.stopMetrics();
    const up = Date.now();
    this.metrics = setInterval(() => {
      send(ws, "metrics", {
        cpu_pct: Math.round(Math.random() * 400) / 10,
        temp_c: 45 + Math.round(Math.random() * 100) / 10,
        throttled: false,
        mem_used_mb: 300 + Math.floor(Math.random() * 100),
        mem_total_mb: 1024,
        uptime_s: Math.floor((Date.now() - up) / 1000),
      });
    }, METRICS_MS);
  }

  stopMetrics() {
    if (this.metrics) clearInterval(this.metrics);
    this.metrics = null;
  }
}

// ---- identity (the same rules as protocol/devicewire/identity.go) ----

/** A fresh P-256 key, its DER SPKI (base64) and the id derived from it. */
async function identity() {
  const key = await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, true, [
    "sign",
  ]);
  const spki = await crypto.subtle.exportKey("spki", key.publicKey);
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", spki));
  return {
    key: key.privateKey,
    publicKey: encoding.b64encode(spki, "std"),
    deviceID: base32(digest).slice(0, 20),
  };
}

/**
 * The bytes whose SHA-256 is HelloDigest. WebCrypto hashes what it signs, so
 * signing the preimage signs the digest the cloud verifies.
 */
function helloPreimage(nonce, deviceID, host) {
  const enc = new TextEncoder();
  const parts = [
    enc.encode("nexiq-hello-v1\0"),
    nonce,
    [0],
    enc.encode(deviceID),
    [0],
    enc.encode(host),
  ];
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

/** An ASN.1 DER ECDSA signature (base64), as Go's ecdsa.VerifyASN1 wants. */
async function sign(key, data) {
  const raw = new Uint8Array(
    await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, key, data),
  );
  const r = derInt(raw.slice(0, 32));
  const s = derInt(raw.slice(32));
  const body = [0x02, r.length, ...r, 0x02, s.length, ...s];
  return encoding.b64encode(new Uint8Array([0x30, body.length, ...body]).buffer, "std");
}

function derInt(b) {
  let i = 0;
  while (i < b.length - 1 && b[i] === 0) i++;
  const v = Array.from(b.slice(i));
  return v[0] & 0x80 ? [0, ...v] : v;
}

/** Lowercase RFC 4648 base32 without padding. */
function base32(bytes) {
  const alphabet = "abcdefghijklmnopqrstuvwxyz234567";
  let bits = 0;
  let value = 0;
  let out = "";
  for (const b of bytes) {
    value = ((value << 8) | b) & 0xfff; // at most 12 bits are pending
    bits += 8;
    while (bits >= 5) {
      out += alphabet[(value >>> (bits - 5)) & 31];
      bits -= 5;
    }
  }
  if (bits > 0) out += alphabet[(value << (5 - bits)) & 31];
  return out;
}

// ---- envelopes ----

const CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

function ulid() {
  let t = Date.now();
  let time = "";
  for (let i = 0; i < 10; i++) {
    time = CROCKFORD[t % 32] + time;
    t = Math.floor(t / 32);
  }
  let rand = "";
  for (let i = 0; i < 16; i++) rand += CROCKFORD[Math.floor(Math.random() * 32)];
  return time + rand;
}

function send(ws, type, payload) {
  if (ws.readyState !== 1) return;
  ws.send(JSON.stringify({ v: 1, id: ulid(), type, ts: new Date().toISOString(), payload }));
}

// ---- options ----

function int(v, d) {
  const n = parseInt(v, 10);
  return Number.isFinite(n) && n > 0 ? n : d;
}

function duration(s) {
  const m = /^(\d+)(ms|s|m|h)$/.exec(String(s).trim());
  if (!m) throw new Error(`not a duration: ${s}`);
  return Number(m[1]) * { ms: 1, s: 1000, m: 60000, h: 3600000 }[m[2]];
}
