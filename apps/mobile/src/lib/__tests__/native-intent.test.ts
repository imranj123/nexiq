import { describe, expect, it } from "@jest/globals";
import { redirectSystemPath } from "../../app/+native-intent";

const go = (path: string) => redirectSystemPath({ path, initial: false });

describe("redirectSystemPath", () => {
  it("opens the sheet from the TV's QR code", () => {
    expect(go("nexiq://setup?ssid=NEXIQ-GH2J&psk=K7M2&pin=482910")).toBe(
      "/add-screen?ssid=NEXIQ-GH2J&psk=K7M2&pin=482910",
    );
  });

  it("opens the sheet on a screen from the nearby notification", () => {
    expect(go("nexiq:///add-screen?ble=AA:BB:CC:DD:EE:FF")).toBe(
      "/add-screen?ble=AA%3ABB%3ACC%3ADD%3AEE%3AFF",
    );
    expect(go("nexiq-dev:///add-screen?ble=4F2A")).toBe("/add-screen?ble=4F2A");
    expect(go("nexiq://add-screen?ble=4F2A")).toBe("/add-screen?ble=4F2A");
  });

  it("brings a checkout or the billing portal back to Billing", () => {
    expect(go("nexiq://billing/return?checkout=done")).toBe("/billing");
    expect(go("nexiq-dev://billing/return?checkout=canceled")).toBe("/billing");
    expect(go("nexiq://billing/return")).toBe("/billing");
  });

  it("opens a validated management challenge without treating setup as authorization", () => {
    const nonce = "A".repeat(43);
    expect(go(`nexiq://manage?device=dev_1&nonce=${nonce}`)).toBe(
      `/manage-screen?device=dev_1&nonce=${nonce}`,
    );
    expect(go("nexiq://manage?device=dev_1&nonce=bad")).toBe(
      "nexiq://manage?device=dev_1&nonce=bad",
    );
  });

  it("leaves anything else alone", () => {
    expect(go("nexiq://setup")).toBe("nexiq://setup");
    expect(go("/device/abc")).toBe("/device/abc");
  });
});
