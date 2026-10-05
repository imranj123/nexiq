// Sealing a screen's new Wi-Fi to it (protocol/wifi-seal.md), for changing
// Wi-Fi through the cloud: the cloud relays an opaque string that only the
// screen can open. Pure, like protocol.ts: the caller passes the randomness,
// and jest checks it against protocol/wifi-seal/vectors.json, the vectors
// the screen's Go code generates.
import { gcm } from "@noble/ciphers/aes.js";
import { p256 } from "@noble/curves/nist.js";
import { expand, extract } from "@noble/hashes/hkdf.js";
import { sha256 } from "@noble/hashes/sha2.js";
import { concat, fromBase64 } from "./protocol";

const LABEL = "nexiq-wifi-seal-v1";
const utf8 = (s: string) => new TextEncoder().encode(s);
/** Random bytes sealWifi needs: an ephemeral key, then a GCM nonce. */
export const SEAL_RANDOM = 32 + 12;

export interface WifiCredentials {
  ssid: string;
  psk: string;
  hidden?: boolean;
}

function b64u(bytes: Uint8Array): string {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  // btoa is in Hermes and in jest's node.
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/**
 * Seals credentials to a screen. `sealingKey` is its base64 DER SPKI
 * (`sealing_key` on the device); `random` is SEAL_RANDOM bytes from a CSPRNG.
 */
export function sealWifi(sealingKey: string, deviceId: string, creds: WifiCredentials, random: Uint8Array): string {
  if (random.length < SEAL_RANDOM) throw new Error("seal: not enough randomness");
  const spki = fromBase64(sealingKey);
  // A P-256 SPKI ends with the uncompressed point.
  const recipient = spki.slice(spki.length - 65);
  if (recipient[0] !== 4) throw new Error("seal: the screen's sealing key isn't a P-256 point");
  const secret = random.slice(0, 32);
  const nonce = random.slice(32, 44);
  const eph = p256.getPublicKey(secret, false);
  const z = p256.getSharedSecret(secret, recipient, true).slice(1);
  const key = expand(sha256, extract(sha256, z, concat(eph, recipient)), utf8(LABEL), 32);
  // Byte for byte what Go's json.Marshal writes: hidden only when true.
  const plain = JSON.stringify(
    creds.hidden ? { ssid: creds.ssid, psk: creds.psk, hidden: true } : { ssid: creds.ssid, psk: creds.psk },
  );
  const aad = concat(utf8(LABEL), new Uint8Array([0]), utf8(deviceId));
  const ct = gcm(key, nonce, aad).encrypt(utf8(plain));
  return `v1.${b64u(eph)}.${b64u(nonce)}.${b64u(ct)}`;
}
