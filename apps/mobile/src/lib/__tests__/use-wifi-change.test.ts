import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { p256 } from "@noble/curves/nist.js";
import { concat, HANDSHAKE_RANDOM, toBase64 } from "../ble/protocol";
import { BleError, Session } from "../ble/session";
import { FakeScreen } from "../ble/testing/fake-screen";
import type { Device } from "../api";

const mockApi = {
  getDevice: jest.fn<(id: string) => Promise<Device>>(),
  changeDeviceWifi: jest.fn<(id: string, ssid: string, sealed: string) => Promise<void>>(),
  createManagementGrant: jest.fn<(id: string, nonce: string) => Promise<{ grant: string }>>(),
};
jest.mock("@/lib/api", () => ({
  ...(jest.requireActual("@/lib/api") as object),
  getDevice: (id: string) => mockApi.getDevice(id),
  changeDeviceWifi: (id: string, ssid: string, sealed: string) => mockApi.changeDeviceWifi(id, ssid, sealed),
  createManagementGrant: (id: string, nonce: string) => mockApi.createManagementGrant(id, nonce),
}));
jest.mock("@/lib/ble/permissions", () => ({ ensureBluetooth: async () => true }));
jest.mock("@/lib/ble/radio", () => ({ randomBytes: (n: number) => crypto.getRandomValues(new Uint8Array(n)) }));

let mockScreen: FakeScreen | null;
const mockFind = jest.fn(async (_id: string, _o: { scopes: string[] }) => {
  if (!mockScreen) throw new BleError("not_nearby", "The screen isn't close enough.");
  const s = await Session.start(mockScreen.transport(), crypto.getRandomValues(new Uint8Array(HANDSHAKE_RANDOM)));
  await s.call("grant", { grant: "owner-grant" });
  return s;
});
jest.mock("@/lib/ble/owner", () => ({
  findOwnedScreen: (id: string, o: { scopes: string[] }) => mockFind(id, o),
}));

// Loaded after the mocks it depends on.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- jest.mock factories run on first require
const { useWifiChange, wifiFailure } = require("../use-wifi-change") as typeof import("../use-wifi-change");

const SPKI_P256 = Uint8Array.from(Buffer.from("3059301306072a8648ce3d020106082a8648ce3d030107034200", "hex"));
const sealingKey = toBase64(concat(SPKI_P256, p256.getPublicKey(p256.utils.randomSecretKey(), false)));

function device(over: Partial<Device> = {}): Device {
  return { id: "dev_1", name: "Lobby", online: true, capabilities: ["wifi"], sealing_key: sealingKey, telemetry: {}, ...over } as unknown as Device;
}

beforeEach(() => {
  jest.useFakeTimers({ doNotFake: ["queueMicrotask", "nextTick", "setImmediate"] });
  mockApi.getDevice.mockReset();
  mockApi.changeDeviceWifi.mockReset();
  mockApi.changeDeviceWifi.mockResolvedValue();
  mockFind.mockClear();
  mockScreen = new FakeScreen({ grant: "owner-grant", owner: {}, scopes: ["wifi"] });
});

afterEach(() => {
  jest.useRealTimers();
});

describe("useWifiChange", () => {
  it("changes Wi-Fi over Bluetooth, from the networks the screen sees", async () => {
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    expect(mockFind).toHaveBeenCalledWith("dev_1", expect.objectContaining({ scopes: ["wifi"] }));
    expect(result.current.step).toBe("networks");
    expect(result.current.networks.map((n) => n.ssid)).toEqual(["Venue", "Guest"]);

    await act(() => result.current.join("Venue", "hunter22"));
    await act(async () => {
      jest.advanceTimersByTime(10);
    });
    await waitFor(() => expect(result.current.step).toBe("done"));
    expect(result.current.outcome).toEqual({ ssid: "Venue" });
    expect(mockScreen!.requests.find((r) => r.op === "wifi")?.body).toEqual({ ssid: "Venue", psk: "hunter22" });
    expect(mockApi.changeDeviceWifi).not.toHaveBeenCalled();
  });

  it("approves management before changing Wi-Fi on a screen that asks for it", async () => {
    const nonce = "A".repeat(43);
    mockApi.createManagementGrant.mockResolvedValue({ grant: "management-grant" });
    mockScreen = new FakeScreen({
      grant: "owner-grant",
      owner: {},
      scopes: ["wifi"],
      management: { required: true },
      ops: {
        management_challenge: () => ({ required: true, nonce }),
        management_approve: () => ({ ok: true }),
      },
    });
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    await act(() => result.current.join("Venue", "hunter22"));
    await act(async () => {
      jest.advanceTimersByTime(10);
    });
    await waitFor(() => expect(result.current.step).toBe("done"));
    expect(mockApi.createManagementGrant).toHaveBeenCalledWith(mockScreen!.id, nonce);
    const ops = mockScreen!.requests.map((r) => r.op);
    expect(ops.indexOf("management_approve")).toBeGreaterThan(-1);
    expect(ops.indexOf("management_approve")).toBeLessThan(ops.indexOf("wifi"));
    expect(mockScreen!.requests.find((r) => r.op === "management_approve")?.body).toEqual({ grant: "management-grant" });
  });

  it("says when the screen went back to its old network", async () => {
    mockScreen = new FakeScreen({
      grant: "owner-grant",
      owner: {},
      wifiOutcome: () => ({ state: "failed", error: "no_internet", restored: "Old" }),
    });
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    await act(() => result.current.join("Venue", "hunter22"));
    await act(async () => {
      jest.advanceTimersByTime(10);
    });
    await waitFor(() => expect(result.current.step).toBe("failed"));
    expect(result.current.outcome).toEqual({ ssid: "Venue", error: "no_internet", restored: "Old" });
    expect(wifiFailure(result.current.outcome!)).toMatch(/couldn't reach the internet.*back on Old/);
  });

  it("asks again when Bluetooth drops mid-switch", async () => {
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    const first = mockScreen!;
    await act(async () => {
      const joining = result.current.join("Venue", "hunter22");
      await joining;
      first.disconnect(); // before any event
    });
    expect(result.current.step).toBe("switching");
    mockScreen = new FakeScreen({ grant: "owner-grant", owner: {} });
    mockScreen.wifi = { state: "joined", ssid: "Venue" };
    await act(async () => {
      jest.advanceTimersByTime(3000);
    });
    await waitFor(() => expect(result.current.step).toBe("done"));
    expect(mockScreen.requests.map((r) => r.op)).toContain("wifi_status");
  });

  it("takes a P13 screen's answer as done", async () => {
    mockScreen = new FakeScreen({ grant: "owner-grant", owner: { legacy: true } });
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    await act(() => result.current.join("Venue", "hunter22"));
    expect(result.current.step).toBe("done");
  });

  it("goes through the cloud for an online screen that isn't close, sealed", async () => {
    mockScreen = null;
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    expect(result.current.step).toBe("manual");

    await act(() => result.current.join("Venue", "hunter22"));
    expect(result.current.step).toBe("switching");
    const [id, ssid, sealed] = mockApi.changeDeviceWifi.mock.calls[0];
    expect([id, ssid]).toEqual(["dev_1", "Venue"]);
    expect(sealed).toMatch(/^v1\.[\w-]+\.[\w-]+\.[\w-]+$/);
    expect(sealed).not.toContain("hunter22");

    mockApi.getDevice.mockResolvedValue(
      device({
        telemetry: {
          status: { net: { ssid: "Old", wifi_change: { state: "failed", ssid: "Venue", error: "join_failed", restored: "Old", at: new Date(Date.now() + 5000).toISOString() } } },
        },
      }),
    );
    await act(async () => {
      jest.advanceTimersByTime(3000);
    });
    await waitFor(() => expect(result.current.step).toBe("failed"));
    expect(result.current.outcome).toEqual({ ssid: "Venue", error: "join_failed", restored: "Old" });
  });

  it("gives up following after 90 s", async () => {
    mockScreen = null;
    mockApi.getDevice.mockResolvedValue(device({ online: false }));
    const { result } = await renderHook(() => useWifiChange(device()));
    await act(() => result.current.start());
    await act(() => result.current.join("Venue", "hunter22"));
    for (let i = 0; i < 31; i++) {
      await act(async () => {
        jest.advanceTimersByTime(3000);
      });
    }
    await waitFor(() => expect(result.current.step).toBe("failed"));
    expect(result.current.outcome?.error).toBe("timeout");
  });

  it("needs the phone close for an offline screen", async () => {
    mockScreen = null;
    const { result } = await renderHook(() => useWifiChange(device({ online: false })));
    await act(() => result.current.start());
    expect(result.current.step).toBe("unreachable");
  });

  it("needs the phone close for a screen too old for the cloud path", async () => {
    mockScreen = null;
    const { result } = await renderHook(() => useWifiChange(device({ capabilities: [] })));
    await act(() => result.current.start());
    expect(result.current.step).toBe("unreachable");
  });
});
