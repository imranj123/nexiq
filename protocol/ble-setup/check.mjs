// An independent check of protocol/ble-setup/vectors.json, written from
// protocol/ble-setup.md alone with Node's crypto (no NEXIQ code). CI's
// contracts job runs it: if it fails, the spec and the implementations
// disagree.
//
//   node protocol/ble-setup/check.mjs
import { readFileSync } from "node:fs";
import crypto from "node:crypto";
const v = JSON.parse(readFileSync(new URL("./vectors.json", import.meta.url), "utf8"));
const b = (s) => Buffer.from(s, "base64");
const hs = v.handshake, spki = b(v.identity.spki);
const pka = b(hs.phone_public), pkb = b(hs.device_public), na = b(hs.na), nb = b(hs.nb);
const ok = (name, cond) => { console.log((cond ? "ok  " : "FAIL") + " " + name); if (!cond) process.exitCode = 1; };
// Device id: first 20 chars of lowercase base32 of SHA-256(spki).
const b32 = (buf) => { const a = "abcdefghijklmnopqrstuvwxyz234567"; let bits = 0, val = 0, out = "";
  for (const x of buf) { val = (val << 8) | x; bits += 8; while (bits >= 5) { out += a[(val >>> (bits - 5)) & 31]; bits -= 5; } } if (bits) out += a[(val << (5 - bits)) & 31]; return out; };
ok("device id", b32(crypto.createHash("sha256").update(spki).digest()).slice(0, 20) === v.identity.device_id);
const cb = crypto.createHash("sha256").update(Buffer.concat([Buffer.from("nexiq-ble-commit-v1"), pka, pkb, nb])).digest();
ok("commitment", cb.equals(b(hs.commitment)));
const signed = Buffer.concat([Buffer.from("nexiq-ble-sig-v1"), spki, pka, pkb, cb]);
ok("signature", crypto.verify("sha256", signed, { key: spki, format: "der", type: "spki", dsaEncoding: "der" }, b(hs.signature)));
const ecdh = crypto.createECDH("prime256v1"); ecdh.setPrivateKey(Buffer.from(hs.phone_private_hex, "hex"));
ok("phone public", ecdh.getPublicKey().equals(pka));
const z = ecdh.computeSecret(pkb);
ok("shared", z.equals(b(hs.shared)));
const T = crypto.createHash("sha256").update(Buffer.concat([Buffer.from("nexiq-ble-v1"), spki, pka, pkb, cb, na, nb])).digest();
const prk = crypto.createHmac("sha256", T).update(z).digest();
const expand = (info, n) => { let t = Buffer.alloc(0), out = Buffer.alloc(0); for (let i = 1; out.length < n; i++) { t = crypto.createHmac("sha256", prk).update(Buffer.concat([t, Buffer.from(info), Buffer.from([i])])).digest(); out = Buffer.concat([out, t]); } return out.subarray(0, n); };
const kpd = expand("nexiq-ble phone->device", 32), kdp = expand("nexiq-ble device->phone", 32);
ok("phone->device key", kpd.equals(b(hs.phone_to_device_key)));
ok("device->phone key", kdp.equals(b(hs.device_to_phone_key)));
ok("code", String(expand("nexiq-ble code", 4).readUInt32BE(0) % 10000).padStart(4, "0") === hs.code);
for (const r of v.records) {
  const key = r.direction === "phone->device" ? kpd : kdp, dir = r.direction === "phone->device" ? 1 : 2;
  const rec = b(r.record); const ctr = rec.readBigUInt64BE(0);
  const iv = Buffer.alloc(12); iv.writeUInt32BE(dir, 0); iv.writeBigUInt64BE(ctr, 4);
  const body = rec.subarray(8), tag = body.subarray(body.length - 16), ct = body.subarray(0, body.length - 16);
  const d = crypto.createDecipheriv("aes-256-gcm", key, iv, { authTagLength: 16 }); d.setAAD(Buffer.from("nexiq-ble-v1")); d.setAuthTag(tag);
  ok(`record ${r.direction} #${r.counter}`, Number(ctr) === r.counter && Buffer.concat([d.update(ct), d.final()]).toString() === r.plaintext);
}
const msg = b(v.fragments.message); let pos = 0, good = true;
v.fragments.values.forEach((fv, i) => { const f = b(fv); const last = i === v.fragments.values.length - 1;
  good &&= f.length <= v.fragments.mtu - 3 && (f[0] & 0x7f) === i % 128 && Boolean(f[0] & 0x80) === last && f.subarray(1).equals(msg.subarray(pos, pos + f.length - 1)); pos += f.length - 1; });
ok("fragments", good && pos === msg.length);
const [p64, s64] = v.grant.token.split(".");
const pub = crypto.createPublicKey({ key: Buffer.concat([Buffer.from("302a300506032b6570032100", "hex"), b(v.grant.public)]), format: "der", type: "spki" });
ok("grant signature", crypto.verify(null, Buffer.from(p64, "base64url"), pub, Buffer.from(s64, "base64url")));
ok("grant payload", JSON.parse(Buffer.from(p64, "base64url")).dev === v.identity.device_id);
const slot = Buffer.alloc(8); slot.writeBigUInt64BE(BigInt(v.owner_token.slot));
const tok = crypto.createHmac("sha256", Buffer.from(v.owner_token.org_key_hex, "hex")).update(Buffer.concat([Buffer.from("nexiq-ble-owner-v1"), Buffer.from(v.owner_token.device_id), slot])).digest().subarray(0, 8);
ok("owner token", tok.toString("hex") === v.owner_token.token_hex);
