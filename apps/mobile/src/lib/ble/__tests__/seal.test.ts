import { describe, expect, it } from "@jest/globals";
import { readFileSync } from "fs";
import { join } from "path";
import { sealWifi } from "../seal";

// The vectors the screen's Go code generates and opens (daemon/internal/wifiseal).
const v = JSON.parse(readFileSync(join(__dirname, "../../../../../../protocol/wifi-seal/vectors.json"), "utf8"));
const hex = (s: string) => new Uint8Array(s.match(/../g)!.map((b) => parseInt(b, 16)));

describe("sealWifi against the shared vectors", () => {
  const random = () => new Uint8Array([...hex(v.ephemeral_private_hex), ...hex(v.nonce_hex)]);

  it("seals to the same string as the screen expects", () => {
    expect(sealWifi(v.recipient_spki, v.device_id, v.credentials, random())).toBe(v.sealed);
  });

  it("binds the string to the device", () => {
    expect(sealWifi(v.recipient_spki, "AAAAAAAAAAAAAAAAAAAA", v.credentials, random())).not.toBe(v.sealed);
  });

  it("refuses too little randomness", () => {
    expect(() => sealWifi(v.recipient_spki, v.device_id, v.credentials, new Uint8Array(8))).toThrow("randomness");
  });
});
