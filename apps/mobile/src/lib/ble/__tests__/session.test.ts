import { describe, expect, it } from "@jest/globals";
import { randomBytes } from "node:crypto";
import { HANDSHAKE_RANDOM } from "../protocol";
import { BleError, readInfo, Session } from "../session";
import { FakeScreen } from "../testing/fake-screen";

const random = () => Uint8Array.from(randomBytes(HANDSHAKE_RANDOM));

describe("Session", () => {
  it("agrees on the code with the screen, and needs authorizing", async () => {
    const screen = new FakeScreen();
    const s = await Session.start(screen.transport(), random(), "Ada's iPhone");
    expect(s.code).toMatch(/^\d{4}$/);
    expect(s.code).toBe(screen.code);
    await expect(s.call("networks")).rejects.toMatchObject({ code: "unauthorized" });
    await s.call("confirm");
    const got = await s.call<{ networks: { ssid: string }[] }>("networks");
    expect(got.networks.map((n) => n.ssid)).toEqual(["Guest", "Venue"]);
  });

  it("takes a grant instead of the code", async () => {
    const screen = new FakeScreen({ grant: "g.sig" });
    const s = await Session.start(screen.transport(), random());
    await expect(s.call("grant", { grant: "other" })).rejects.toMatchObject({ code: "grant_refused" });
    await s.call("grant", { grant: "g.sig" });
    expect(screen.authorized).toBe(true);
  });

  it("fragments at a small MTU", async () => {
    const screen = new FakeScreen({ mtu: 23 });
    const s = await Session.start(screen.transport(), random());
    await s.call("confirm");
    await expect(s.call("networks")).resolves.toBeTruthy();
  });

  it("delivers status events", async () => {
    const screen = new FakeScreen();
    const s = await Session.start(screen.transport(), random());
    const seen: string[] = [];
    s.onStatus((e) => seen.push(e.state));
    screen.status({ state: "connecting" });
    screen.status({ state: "claimed" });
    expect(seen).toEqual(["connecting", "claimed"]);
  });

  it("refuses a screen whose id isn't its key's", async () => {
    const screen = new FakeScreen();
    const t = screen.transport();
    const info = { ...screen.info(), device_id: "aaaaaaaaaaaaaaaaaaaa" };
    t.read = async () => new TextEncoder().encode(JSON.stringify(info));
    await expect(readInfo(t)).rejects.toBeInstanceOf(BleError);
  });

  it("refuses a commitment signed by another key", async () => {
    const screen = new FakeScreen();
    const other = new FakeScreen();
    // Info from one screen, the handshake from another: a relay.
    await expect(Session.start(screen.transport(), random(), undefined, other.info())).rejects.toMatchObject({ code: "handshake" });
  });

  it("closes on a record that doesn't open, and on a lost link", async () => {
    const screen = new FakeScreen();
    const s = await Session.start(screen.transport(), random());
    let dropped = 0;
    s.onDisconnect(() => dropped++);
    const pending = s.call("confirm");
    screen.tamper();
    await expect(pending).rejects.toMatchObject({ code: "tampered" });
    expect(dropped).toBe(1);
    await expect(s.call("networks")).rejects.toMatchObject({ code: "disconnected" });

    const far = new FakeScreen();
    const again = await Session.start(far.transport(), random());
    let lost = 0;
    again.onDisconnect(() => lost++);
    far.disconnect();
    expect(lost).toBe(1);
    await expect(again.call("networks")).rejects.toMatchObject({ code: "disconnected" });
  });
});
