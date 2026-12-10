// A screen's side of the BLE setup protocol, for jest: what
// daemon/internal/blesetup does, built from the same primitives, so a test
// drives the phone's code with real frames. Test-only; nothing in the app
// imports it.
import { p256 } from "@noble/curves/nist.js";
import { randomBytes } from "node:crypto";
import {
  Assembler,
  commitment,
  concat,
  DEVICE_TO_PHONE,
  derive,
  deviceId,
  fragment,
  fromBase64,
  Opener,
  PHONE_TO_DEVICE,
  Sealer,
  toBase64,
} from "../protocol";
import type { ScreenInfo, Transport, WifiEvent } from "../session";

const SPKI_P256 = Uint8Array.from(
  Buffer.from("3059301306072a8648ce3d020106082a8648ce3d030107034200", "hex"),
);
const utf8 = new TextEncoder();
const text = new TextDecoder();

type Request = { id: number; op: string; body?: Record<string, unknown> };
type Handler = (req: Request, screen: FakeScreen) => unknown;

export interface FakeScreenOptions {
  name?: string;
  claimed?: boolean;
  recovery?: boolean;
  /** An OS 1 screen that asks for management approval (Info's `management`). */
  management?: { required: boolean };
  /** The grant the screen accepts (any other is refused). */
  grant?: string;
  mtu?: number;
  /** Replaces or adds operations. Throw a {code, detail} to refuse. */
  ops?: Record<string, Handler>;
  /**
   * A claimed screen's owner service (protocol/ble-setup.md, Owner
   * operations): grant only. `legacy` is a P13 screen: no `ops` in Info, a
   * `wifi` that answers once joined, and no `command`.
   */
  owner?: { legacy?: boolean };
  /** The scopes the accepted grant carries (`scp`); undefined: none, allow all. */
  scopes?: string[];
  /** How a Wi-Fi change ends; joined by default. */
  wifiOutcome?: (ssid: string, psk: string) => Omit<WifiEvent, "ssid">;
}

const OWNER_OPS = ["info", "networks", "status", "ota_status", "wifi", "wifi_status", "identify", "command"];
const COMMANDS = ["key", "display_power", "identify", "refresh", "reboot"];

export class FakeScreen {
  readonly secret = p256.utils.randomSecretKey();
  readonly spki = concat(SPKI_P256, p256.getPublicKey(this.secret, false));
  readonly id = deviceId(this.spki);
  nonce = toBase64(randomBytes(16));
  code = "";
  authorized = false;
  requests: Request[] = [];
  private notify = new Set<
    (char: "handshake" | "reply", v: Uint8Array) => void
  >();
  private drop = new Set<() => void>();
  private hs = new Assembler();
  private rq = new Assembler();
  private eph?: Uint8Array;
  private pka?: Uint8Array;
  private nb?: Uint8Array;
  private cb?: Uint8Array;
  private seal?: Sealer;
  private open?: Opener;
  connected = false;
  /** Commands run over the owner service, in order. */
  commands: { name: string; args?: unknown }[] = [];
  /** The latest Wi-Fi event, for wifi_status. */
  wifi: WifiEvent = { state: "idle" };

  constructor(readonly o: FakeScreenOptions = {}) {}

  info(): ScreenInfo {
    return {
      v: 1,
      device_id: this.id,
      public_key: toBase64(this.spki),
      name: this.o.name ?? "Lobby",
      version: "2026.10.0",
      claimed: this.o.owner ? true : (this.o.claimed ?? false),
      recovery: this.o.recovery,
      ...(this.o.management ? { management: this.o.management } : {}),
      setup_nonce: this.nonce,
      services: [this.service],
      ...(this.o.owner && !this.o.owner.legacy ? { ops: OWNER_OPS } : {}),
    };
  }

  get service(): "setup" | "owner" {
    return this.o.owner ? "owner" : "setup";
  }

  /** A connection to it, as the radio gives one. */
  transport(): Transport & { service: "setup" | "owner" } {
    this.connected = true;
    const mtu = this.o.mtu ?? 185;
    return {
      mtu,
      service: this.service,
      read: async () => utf8.encode(JSON.stringify(this.info())),
      write: async (char, value) => {
        // A GATT write returns before the notification it causes.
        queueMicrotask(() =>
          char === "handshake"
            ? this.onHandshake(value)
            : this.onRequest(value),
        );
      },
      onNotify: (l) => {
        this.notify.add(l);
        return () => this.notify.delete(l);
      },
      onDisconnect: (l) => {
        this.drop.add(l);
        return () => this.drop.delete(l);
      },
      close: () => {
        this.connected = false;
      },
    };
  }

  /** Pushes a status event, as the screen does when provisioning moves. */
  status(body: Record<string, unknown>) {
    this.reply({ ok: true, event: "status", body });
  }

  /** Pushes any event. */
  event(name: string, body: unknown) {
    this.reply({ ok: true, event: name, body });
  }

  /** Drops the link, as walking out of range does. */
  disconnect() {
    this.connected = false;
    for (const l of [...this.drop]) l();
  }

  /** Sends a record the phone can't open. */
  tamper() {
    const rec = this.seal!.seal(utf8.encode("{}"));
    rec[rec.length - 1] ^= 1;
    this.send("reply", rec);
  }

  private send(char: "handshake" | "reply", msg: Uint8Array) {
    for (const f of fragment(msg, this.o.mtu ?? 185))
      for (const l of [...this.notify]) l(char, f);
  }

  private onHandshake(v: Uint8Array) {
    const raw = this.hs.add(v);
    if (!raw) return;
    const m = JSON.parse(text.decode(raw)) as {
      t: string;
      pk?: string;
      n?: string;
    };
    if (m.t === "hello") {
      this.pka = fromBase64(m.pk!);
      this.eph = p256.utils.randomSecretKey();
      const pkb = p256.getPublicKey(this.eph, false);
      this.nb = Uint8Array.from(randomBytes(16));
      this.cb = commitment(this.pka, pkb, this.nb);
      const signed = concat(
        utf8.encode("nexiq-ble-sig-v1"),
        this.spki,
        this.pka,
        pkb,
        this.cb,
      );
      const sig = p256.sign(signed, this.secret, { format: "der" });
      this.send(
        "handshake",
        utf8.encode(
          JSON.stringify({
            t: "commit",
            pk: toBase64(pkb),
            c: toBase64(this.cb),
            sig: toBase64(sig),
          }),
        ),
      );
    } else if (m.t === "nonce") {
      const pkb = p256.getPublicKey(this.eph!, false);
      const z = p256.getSharedSecret(this.eph!, this.pka!, true).slice(1);
      const keys = derive(
        z,
        this.spki,
        this.pka!,
        pkb,
        this.cb!,
        fromBase64(m.n!),
        this.nb!,
      );
      this.code = keys.code;
      this.seal = new Sealer(keys.deviceToPhone, DEVICE_TO_PHONE);
      this.open = new Opener(keys.phoneToDevice, PHONE_TO_DEVICE);
      this.send(
        "handshake",
        utf8.encode(JSON.stringify({ t: "reveal", n: toBase64(this.nb!) })),
      );
    }
  }

  private reply(m: object) {
    this.send("reply", this.seal!.seal(utf8.encode(JSON.stringify(m))));
  }

  private onRequest(v: Uint8Array) {
    const rec = this.rq.add(v);
    if (!rec) return;
    const req = JSON.parse(text.decode(this.open!.open(rec))) as Request;
    this.requests.push(req);
    const refuse = (code: string, detail: string) =>
      this.reply({ id: req.id, ok: false, error: { code, detail } });
    const custom = this.o.ops?.[req.op];
    if (custom) {
      try {
        this.reply({ id: req.id, ok: true, body: custom(req, this) });
      } catch (e) {
        const err = e as { code?: string; detail?: string };
        refuse(err.code ?? "failed", err.detail ?? String(e));
      }
      return;
    }
    switch (req.op) {
      case "grant":
        if (this.o.grant && req.body?.grant === this.o.grant) {
          this.authorized = true;
          this.nonce = toBase64(randomBytes(16));
          return this.reply({ id: req.id, ok: true });
        }
        return refuse(
          "grant_refused",
          "That grant isn't for this screen, or it has been used.",
        );
      case "confirm":
        if (this.o.owner) return refuse("unexpected", "Nothing to confirm.");
        this.authorized = true;
        return this.reply({ id: req.id, ok: true });
      case "reject":
        this.reply({ id: req.id, ok: true });
        return this.disconnect();
    }
    if (!this.authorized)
      return refuse(
        "unauthorized",
        "Confirm the code on the screen, or present a grant, first.",
      );
    switch (req.op) {
      case "networks":
        return this.reply({
          id: req.id,
          ok: true,
          body: {
            networks: [
              { ssid: "Guest", signal: 40, security: "WPA2" },
              { ssid: "Venue", signal: 80, security: "WPA2" },
            ],
          },
        });
      case "provision":
        if (this.o.owner) break;
        return this.reply({ id: req.id, ok: true, body: { state: "connecting" } });
    }
    if (this.o.owner) {
      const legacy = !!this.o.owner.legacy;
      const scoped = (scope: string) => !this.o.scopes || this.o.scopes.includes(scope);
      switch (req.op) {
        case "wifi": {
          if (!scoped("wifi")) return refuse("forbidden", "This grant doesn't allow changing Wi-Fi.");
          const body = req.body as { ssid: string; psk?: string };
          const outcome = this.o.wifiOutcome?.(body.ssid, body.psk ?? "") ?? { state: "joined" as const };
          if (legacy) {
            if (outcome.state === "failed") return refuse("join_failed", "The screen couldn't join that network.");
            return this.reply({ id: req.id, ok: true, body: { ok: true } });
          }
          if (this.wifi.state === "joining" || this.wifi.state === "checking") return refuse("busy", "A change is already running.");
          this.reply({ id: req.id, ok: true, body: { accepted: true } });
          const steps: WifiEvent[] = [
            { state: "joining", ssid: body.ssid },
            { state: "checking", ssid: body.ssid },
            { ...outcome, ssid: body.ssid },
          ];
          const next = () => {
            const e = steps.shift();
            if (!e || !this.connected) return;
            this.wifi = e;
            this.event("wifi", e);
            setTimeout(next, 0);
          };
          setTimeout(next, 0);
          return;
        }
        case "wifi_status":
          if (legacy) break;
          return this.reply({ id: req.id, ok: true, body: this.wifi });
        case "identify":
          if (!scoped("remote")) return refuse("forbidden", "This grant doesn't allow the remote.");
          this.commands.push({ name: "identify" });
          return this.reply({ id: req.id, ok: true, body: { ok: true } });
        case "command": {
          if (legacy) break;
          if (!scoped("remote")) return refuse("forbidden", "This grant doesn't allow the remote.");
          const c = req.body as { name: string; args?: unknown };
          if (!COMMANDS.includes(c.name)) return refuse("forbidden", `${c.name} isn't allowed over Bluetooth.`);
          this.commands.push(c);
          return this.reply({ id: req.id, ok: true, body: {} });
        }
      }
    }
    refuse("unknown_op", `This screen doesn't know ${req.op}.`);
  }
}
