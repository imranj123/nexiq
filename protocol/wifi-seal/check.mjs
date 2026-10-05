// An independent check of protocol/wifi-seal/vectors.json, written from
// protocol/wifi-seal.md alone with Node's crypto (no NEXIQ code). CI's
// contracts job runs it.
//
//   node protocol/wifi-seal/check.mjs
import { readFileSync } from "node:fs";
import crypto from "node:crypto";
const v = JSON.parse(readFileSync(new URL("./vectors.json", import.meta.url), "utf8"));
const ok = (name, cond) => { console.log((cond ? "ok  " : "FAIL") + " " + name); if (!cond) process.exitCode = 1; };
const u = (s) => Buffer.from(s, "base64url");
const label = "nexiq-wifi-seal-v1";
const r = crypto.createECDH("prime256v1"); r.setPrivateKey(Buffer.from(v.recipient_private_hex, "hex"));
const rRaw = r.getPublicKey();
const spki = crypto.createPublicKey({ key: Buffer.from(v.recipient_spki, "base64"), format: "der", type: "spki" });
ok("recipient spki", spki.export({ format: "jwk" }).x === rRaw.subarray(1, 33).toString("base64url"));
const e = crypto.createECDH("prime256v1"); e.setPrivateKey(Buffer.from(v.ephemeral_private_hex, "hex"));
const [ver, e64, n64, c64] = v.sealed.split(".");
ok("version", ver === "v1");
ok("ephemeral public", u(e64).equals(e.getPublicKey()));
ok("nonce", u(n64).equals(Buffer.from(v.nonce_hex, "hex")));
const z = r.computeSecret(u(e64));
const key = Buffer.from(crypto.hkdfSync("sha256", z, Buffer.concat([u(e64), rRaw]), label, 32));
const ct = u(c64), tag = ct.subarray(ct.length - 16);
const d = crypto.createDecipheriv("aes-256-gcm", key, u(n64), { authTagLength: 16 });
d.setAAD(Buffer.concat([Buffer.from(label + "\0"), Buffer.from(v.device_id)])); d.setAuthTag(tag);
const plain = Buffer.concat([d.update(ct.subarray(0, ct.length - 16)), d.final()]).toString();
ok("opens", plain === JSON.stringify(v.credentials));
