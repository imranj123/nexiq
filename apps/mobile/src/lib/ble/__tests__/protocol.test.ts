import { describe, expect, it } from "@jest/globals";
import { readFileSync } from "fs";
import { join } from "path";

import {
  Assembler,
  deviceId,
  fragment,
  fromBase64,
  Handshake,
  HANDSHAKE_RANDOM,
  Opener,
  ownerToken,
  PHONE_TO_DEVICE,
  DEVICE_TO_PHONE,
  resolveOwner,
  Sealer,
  toBase64,
  toHex,
} from "../protocol";

// The same vectors the screen's Go code passes (daemon/internal/blesetup).
const v = JSON.parse(readFileSync(join(__dirname, "../../../../../../protocol/ble-setup/vectors.json"), "utf8"));
const hex = (s: string) => new Uint8Array(s.match(/../g)!.map((b) => parseInt(b, 16)));
const text = (b: Uint8Array) => new TextDecoder().decode(b);

describe("BLE protocol against the shared vectors", () => {
  const spki = fromBase64(v.identity.spki);
  const hs = v.handshake;

  it("derives the device id", () => {
    expect(deviceId(spki)).toBe(v.identity.device_id);
  });

  it("runs the handshake to the same keys and code", () => {
    const h = new Handshake(spki, new Uint8Array(), { secret: hex(hs.phone_private_hex), na: fromBase64(hs.na) });
    expect(toBase64(h.pka)).toBe(hs.phone_public);
    const nonce = h.onCommit({ t: "commit", pk: hs.device_public, c: hs.commitment, sig: hs.signature }) as { n: string };
    expect(nonce.n).toBe(hs.na);
    const keys = h.onReveal({ t: "reveal", n: hs.nb });
    expect(toBase64(keys.phoneToDevice)).toBe(hs.phone_to_device_key);
    expect(toBase64(keys.deviceToPhone)).toBe(hs.device_to_phone_key);
    expect(keys.code).toBe(hs.code);
  });

  it("refuses a forged signature and a reveal that doesn't match", () => {
    const h = new Handshake(spki, new Uint8Array(), { secret: hex(hs.phone_private_hex), na: fromBase64(hs.na) });
    const sig = fromBase64(hs.signature);
    sig[sig.length - 1] ^= 1;
    expect(() => h.onCommit({ t: "commit", pk: hs.device_public, c: hs.commitment, sig: toBase64(sig) })).toThrow("signature");
    const ok = new Handshake(spki, new Uint8Array(), { secret: hex(hs.phone_private_hex), na: fromBase64(hs.na) });
    ok.onCommit({ t: "commit", pk: hs.device_public, c: hs.commitment, sig: hs.signature });
    expect(() => ok.onReveal({ t: "reveal", n: toBase64(new Uint8Array(16)) })).toThrow("commitment");
  });

  it("seals and opens the vectors' records", () => {
    const pd = new Sealer(fromBase64(hs.phone_to_device_key), PHONE_TO_DEVICE);
    const dp = new Opener(fromBase64(hs.device_to_phone_key), DEVICE_TO_PHONE);
    const [first, second, reply] = v.records;
    expect(toBase64(pd.seal(new TextEncoder().encode(first.plaintext)))).toBe(first.record);
    expect(toBase64(pd.seal(new TextEncoder().encode(second.plaintext)))).toBe(second.record);
    expect(text(dp.open(fromBase64(reply.record)))).toBe(reply.plaintext);
    // Replayed, and out of order.
    expect(() => dp.open(fromBase64(reply.record))).toThrow();
  });

  it("fragments the way the screen does", () => {
    const msg = fromBase64(v.fragments.message);
    expect(fragment(msg, v.fragments.mtu).map(toBase64)).toEqual(v.fragments.values);
    const a = new Assembler();
    let whole: Uint8Array | null = null;
    for (const f of v.fragments.values) whole = a.add(fromBase64(f)) ?? whole;
    expect(toBase64(whole!)).toBe(v.fragments.message);
    expect(() => new Assembler().add(fromBase64(v.fragments.values[1]))).toThrow("fragment");
  });

  it("recognizes its organization's screens by their owner token", () => {
    const t = v.owner_token;
    expect(toHex(ownerToken(hex(t.org_key_hex), t.device_id, t.slot))).toBe(t.token_hex);
    const now = t.slot * 900 * 1000 + 10;
    expect(resolveOwner(hex(t.org_key_hex), hex(t.token_hex), ["other", t.device_id], now)).toBe(t.device_id);
    expect(resolveOwner(hex(t.org_key_hex), hex(t.token_hex), ["other"], now)).toBeNull();
    expect(resolveOwner(new Uint8Array(32), hex(t.token_hex), [t.device_id], now)).toBeNull();
  });


  it("makes a usable random handshake", () => {
    const random = new Uint8Array(HANDSHAKE_RANDOM).map((_, i) => (i * 37 + 11) & 0xff);
    const h = new Handshake(spki, random);
    expect(h.pka.length).toBe(65);
    expect(() => new Handshake(spki, new Uint8Array(10))).toThrow("randomness");
  });
});
