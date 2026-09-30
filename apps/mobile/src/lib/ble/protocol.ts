// The phone's side of the BLE setup protocol (protocol/ble-setup.md, ADR
// 0018): fragments, the handshake, records and owner tokens. Pure: no
// radio, no randomness of its own (the caller passes random bytes), so it
// runs the same in the app and in jest, where it's checked against
// protocol/ble-setup/vectors.json — the vectors the screen's Go code passes
// too. The radio is modules/nexiq-ble.
import { gcm } from "@noble/ciphers/aes.js";
import { p256 } from "@noble/curves/nist.js";
import { expand, extract } from "@noble/hashes/hkdf.js";
import { hmac } from "@noble/hashes/hmac.js";
import { sha256 } from "@noble/hashes/sha2.js";

export const SETUP_SERVICE = "67fb0001-9609-41ce-8011-b56dd681fc4f";
export const OWNER_SERVICE = "67fb0002-9609-41ce-8011-b56dd681fc4f";

/** A service's characteristic UUIDs. */
export function characteristics(service: string) {
  const p = service === OWNER_SERVICE ? "67fb02" : "67fb01";
  const s = "-9609-41ce-8011-b56dd681fc4f";
  return { info: `${p}01${s}`, handshake: `${p}02${s}`, request: `${p}03${s}`, reply: `${p}04${s}` };
}

export const MAX_MESSAGE = 64 * 1024;
const NONCE_SIZE = 16;
const utf8 = (s: string) => new TextEncoder().encode(s);
const AAD = utf8("nexiq-ble-v1");

// ── Bytes ────────────────────────────────────────────────────────────────

export function concat(...parts: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

export function equal(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a[i] ^ b[i];
  return diff === 0;
}

const B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

export function toBase64(bytes: Uint8Array): string {
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const n = (bytes[i] << 16) | ((bytes[i + 1] ?? 0) << 8) | (bytes[i + 2] ?? 0);
    out += B64[(n >> 18) & 63] + B64[(n >> 12) & 63];
    out += i + 1 < bytes.length ? B64[(n >> 6) & 63] : "=";
    out += i + 2 < bytes.length ? B64[n & 63] : "=";
  }
  return out;
}

export function fromBase64(s: string): Uint8Array {
  const clean = s.replace(/[\s=]/g, "").replace(/-/g, "+").replace(/_/g, "/");
  const out: number[] = [];
  let bits = 0;
  let val = 0;
  for (const c of clean) {
    const i = B64.indexOf(c);
    if (i < 0) throw new Error("ble: bad base64");
    val = (val << 6) | i;
    bits += 6;
    if (bits >= 8) {
      bits -= 8;
      out.push((val >> bits) & 0xff);
    }
  }
  return new Uint8Array(out);
}

export function toHex(b: Uint8Array): string {
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}

// ── Identity ─────────────────────────────────────────────────────────────

/** A device's id from its public key (DER SPKI): lowercase base32 of SHA-256, 20 characters. */
export function deviceId(spki: Uint8Array): string {
  const a = "abcdefghijklmnopqrstuvwxyz234567";
  let bits = 0;
  let val = 0;
  let out = "";
  for (const x of sha256(spki)) {
    val = ((val << 8) | x) & 0xffff;
    bits += 8;
    while (bits >= 5) {
      out += a[(val >>> (bits - 5)) & 31];
      bits -= 5;
    }
  }
  return out.slice(0, 20);
}

/** The uncompressed P-256 point inside a DER SubjectPublicKeyInfo. */
function spkiPoint(spki: Uint8Array): Uint8Array {
  const point = spki.slice(spki.length - 65);
  if (point[0] !== 0x04) throw new Error("ble: the screen's key isn't an uncompressed P-256 key");
  return point;
}

// ── Fragments ────────────────────────────────────────────────────────────

/** Splits a message into GATT values of at most mtu-3 bytes. */
export function fragment(msg: Uint8Array, mtu: number): Uint8Array[] {
  const room = mtu - 4;
  if (room < 1) throw new Error(`ble: MTU ${mtu} is too small`);
  if (msg.length > MAX_MESSAGE) throw new Error("ble: message too large");
  const out: Uint8Array[] = [];
  for (let i = 0, at = 0; ; i++) {
    const n = Math.min(room, msg.length - at);
    const last = at + n === msg.length;
    out.push(concat(new Uint8Array([(i % 128) | (last ? 0x80 : 0)]), msg.slice(at, at + n)));
    at += n;
    if (last) return out;
  }
}

/** Rebuilds messages from GATT values. */
export class Assembler {
  private parts: Uint8Array[] = [];
  private size = 0;

  /** Takes one value; returns the message once its last fragment is in. */
  add(v: Uint8Array): Uint8Array | null {
    if (v.length < 1 || (v[0] & 0x7f) !== this.parts.length % 128 || this.size + v.length - 1 > MAX_MESSAGE) {
      this.parts = [];
      this.size = 0;
      throw new Error("ble: bad fragment");
    }
    this.parts.push(v.slice(1));
    this.size += v.length - 1;
    if ((v[0] & 0x80) === 0) return null;
    const msg = concat(...this.parts);
    this.parts = [];
    this.size = 0;
    return msg;
  }
}

// ── Handshake ────────────────────────────────────────────────────────────

export interface Keys {
  phoneToDevice: Uint8Array;
  deviceToPhone: Uint8Array;
  /** The 4 digits the TV shows. */
  code: string;
}

export function commitment(pka: Uint8Array, pkb: Uint8Array, nb: Uint8Array): Uint8Array {
  return sha256(concat(utf8("nexiq-ble-commit-v1"), pka, pkb, nb));
}

export function derive(z: Uint8Array, spki: Uint8Array, pka: Uint8Array, pkb: Uint8Array, cb: Uint8Array, na: Uint8Array, nb: Uint8Array): Keys {
  const t = sha256(concat(utf8("nexiq-ble-v1"), spki, pka, pkb, cb, na, nb));
  const prk = extract(sha256, z, t);
  const code = expand(sha256, prk, utf8("nexiq-ble code"), 4);
  const n = ((code[0] << 24) >>> 0) + (code[1] << 16) + (code[2] << 8) + code[3];
  return {
    phoneToDevice: expand(sha256, prk, utf8("nexiq-ble phone->device"), 32),
    deviceToPhone: expand(sha256, prk, utf8("nexiq-ble device->phone"), 32),
    code: String(n % 10000).padStart(4, "0"),
  };
}

/** How many random bytes a Handshake takes. */
export const HANDSHAKE_RANDOM = 48 + NONCE_SIZE;

type Commit = { t: "commit"; pk: string; c: string; sig: string };
type Reveal = { t: "reveal"; n: string };

/**
 * The phone's half of one handshake: hello, then the nonce once the
 * commitment is in, then the keys once the screen reveals.
 */
export class Handshake {
  readonly pka: Uint8Array;
  private readonly secret: Uint8Array;
  private readonly spki: Uint8Array;
  private pkb?: Uint8Array;
  private cb?: Uint8Array;
  private na?: Uint8Array;

  /** HANDSHAKE_RANDOM random bytes: 48 for the ephemeral key, 16 for Na. */
  constructor(spki: Uint8Array, random: Uint8Array, fixed?: { secret: Uint8Array; na: Uint8Array }) {
    this.spki = spki;
    if (fixed) {
      // The shared vectors fix the key and nonce.
      this.secret = fixed.secret;
      this.na = fixed.na;
    } else {
      if (random.length < HANDSHAKE_RANDOM) throw new Error("ble: not enough randomness");
      // Mapped onto the curve's field (needs 48 bytes for P-256), uniformly.
      this.secret = p256.utils.randomSecretKey(random.slice(0, 48));
      this.na = random.slice(48, 48 + NONCE_SIZE);
    }
    this.pka = p256.getPublicKey(this.secret, false);
  }

  hello(phone?: string): object {
    return { t: "hello", pk: toBase64(this.pka), ...(phone ? { phone: phone.slice(0, 40) } : {}) };
  }

  /** Checks the screen's signature; returns the nonce message. */
  onCommit(m: Commit): object {
    const pkb = fromBase64(m.pk);
    const cb = fromBase64(m.c);
    const signed = concat(utf8("nexiq-ble-sig-v1"), this.spki, this.pka, pkb, cb);
    if (!p256.verify(fromBase64(m.sig), signed, spkiPoint(this.spki), { format: "der", lowS: false })) {
      throw new Error("ble: the screen's signature doesn't verify");
    }
    this.pkb = pkb;
    this.cb = cb;
    return { t: "nonce", n: toBase64(this.na!) };
  }

  /** Checks the reveal against the commitment; returns the session keys. */
  onReveal(m: Reveal): Keys {
    if (!this.pkb || !this.cb || !this.na) throw new Error("ble: reveal before commit");
    const nb = fromBase64(m.n);
    if (!equal(commitment(this.pka, this.pkb, nb), this.cb)) {
      throw new Error("ble: the screen's reveal doesn't match its commitment");
    }
    const z = p256.getSharedSecret(this.secret, this.pkb, true).slice(1);
    return derive(z, this.spki, this.pka, this.pkb, this.cb, this.na, nb);
  }
}

// ── Records ──────────────────────────────────────────────────────────────

export const PHONE_TO_DEVICE = 1;
export const DEVICE_TO_PHONE = 2;

function nonce(dir: number, counter: bigint): Uint8Array {
  const n = new Uint8Array(12);
  const v = new DataView(n.buffer);
  v.setUint32(0, dir);
  v.setBigUint64(4, counter);
  return n;
}

/** Seals records in one direction, counting from 0. */
export class Sealer {
  private next = 0n;
  constructor(
    private readonly key: Uint8Array,
    private readonly dir: number,
  ) {}

  seal(plaintext: Uint8Array): Uint8Array {
    const head = new Uint8Array(8);
    new DataView(head.buffer).setBigUint64(0, this.next);
    const out = concat(head, gcm(this.key, nonce(this.dir, this.next), AAD).encrypt(plaintext));
    this.next++;
    return out;
  }
}

/** Opens records in one direction, in order. */
export class Opener {
  private next = 0n;
  constructor(
    private readonly key: Uint8Array,
    private readonly dir: number,
  ) {}

  open(record: Uint8Array): Uint8Array {
    if (record.length < 8 + 16) throw new Error("ble: bad record");
    const counter = new DataView(record.buffer, record.byteOffset, 8).getBigUint64(0);
    if (counter !== this.next) throw new Error("ble: record out of order");
    const plain = gcm(this.key, nonce(this.dir, counter), AAD).decrypt(record.slice(8));
    this.next++;
    return plain;
  }
}

// ── Owner beacon ─────────────────────────────────────────────────────────

/** The 8 bytes a claimed screen advertises in slot (unix seconds / 900). */
export function ownerToken(orgKey: Uint8Array, id: string, slot: number): Uint8Array {
  const s = new Uint8Array(8);
  new DataView(s.buffer).setBigUint64(0, BigInt(slot));
  return hmac(sha256, orgKey, concat(utf8("nexiq-ble-owner-v1"), utf8(id), s)).slice(0, 8);
}

/** Which of the organization's screens (by id) an owner token names, if any. */
export function resolveOwner(orgKey: Uint8Array, token: Uint8Array, ids: string[], now = Date.now()): string | null {
  const slot = Math.floor(now / 1000 / 900);
  for (const id of ids) {
    for (const s of [slot - 1, slot, slot + 1]) {
      if (equal(ownerToken(orgKey, id, s), token)) return id;
    }
  }
  return null;
}
