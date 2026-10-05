import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { HANDSHAKE_RANDOM } from "../ble/protocol";
import { Session } from "../ble/session";
import { FakeScreen } from "../ble/testing/fake-screen";

const mockCommandDevice = jest.fn<(id: string, action: string) => Promise<"sent" | "queued">>();
jest.mock("@/lib/api", () => ({
  ...(jest.requireActual("@/lib/api") as object),
  commandDevice: (id: string, action: string) => mockCommandDevice(id, action),
}));
let mockAllowed = true;
jest.mock("@/lib/ble/permissions", () => ({ hasBluetooth: async () => mockAllowed }));

let mockScreen: FakeScreen;
const mockFind = jest.fn(async (_id: string, _o: { scopes: string[]; signal?: AbortSignal }) => {
  const s = await Session.start(mockScreen.transport(), crypto.getRandomValues(new Uint8Array(HANDSHAKE_RANDOM)));
  await s.call("grant", { grant: "owner-grant" });
  return s;
});
jest.mock("@/lib/ble/owner", () => ({
  findOwnedScreen: (id: string, o: { scopes: string[]; signal?: AbortSignal }) => mockFind(id, o),
}));

// Loaded after the mocks it depends on.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- jest.mock factories run on first require
const { useScreenLink, IDLE_MS } = require("../use-screen-link") as typeof import("../use-screen-link");

beforeEach(() => {
  jest.useFakeTimers({ doNotFake: ["queueMicrotask", "nextTick", "setImmediate"] });
  mockCommandDevice.mockReset();
  mockCommandDevice.mockResolvedValue("sent");
  mockFind.mockClear();
  mockAllowed = true;
  mockScreen = new FakeScreen({ grant: "owner-grant", owner: {}, scopes: ["remote"] });
});

afterEach(() => {
  jest.useRealTimers();
});

describe("useScreenLink", () => {
  it("goes through the cloud until the screen is found, then over Bluetooth", async () => {
    const { result } = await renderHook(() => useScreenLink("dev_1", true));
    expect(result.current.via).toBe("internet");
    await act(async () => result.current.open());
    await waitFor(() => expect(result.current.via).toBe("nearby"));
    expect(mockFind).toHaveBeenCalledWith("dev_1", expect.objectContaining({ scopes: ["remote"] }));

    await act(async () => {
      await result.current.send("up");
      await result.current.send("sleep");
      await result.current.send("restart");
    });
    expect(mockScreen.commands).toEqual([
      { name: "key", args: { key: "up" } },
      { name: "display_power", args: { on: false } },
      { name: "reboot" },
    ]);
    expect(mockCommandDevice).not.toHaveBeenCalled();
  });

  it("keeps presses in order", async () => {
    const { result } = await renderHook(() => useScreenLink("dev_1", true));
    await act(async () => result.current.open());
    await waitFor(() => expect(result.current.via).toBe("nearby"));
    await act(async () => {
      await Promise.all(["up", "down", "left", "right", "ok"].map((k) => result.current.send(k as "up")));
    });
    expect(mockScreen.commands.map((c) => (c.args as { key: string }).key)).toEqual(["up", "down", "left", "right", "ok"]);
  });

  it("falls back to the cloud for a screen without the remote over Bluetooth", async () => {
    mockScreen = new FakeScreen({ grant: "owner-grant", owner: { legacy: true } });
    const { result } = await renderHook(() => useScreenLink("dev_1", true));
    await act(async () => result.current.open());
    await waitFor(() => expect(mockFind).toHaveBeenCalled());
    await waitFor(() => expect(result.current.via).toBe("internet"));
    await act(async () => {
      await result.current.send("ok");
    });
    expect(mockCommandDevice).toHaveBeenCalledWith("dev_1", "ok");
  });

  it("falls back to the cloud when the grant doesn't allow the remote", async () => {
    mockScreen = new FakeScreen({ grant: "owner-grant", owner: {}, scopes: ["wifi"] });
    const { result } = await renderHook(() => useScreenLink("dev_1", true));
    await act(async () => result.current.open());
    await waitFor(() => expect(result.current.via).toBe("nearby"));
    let got: string | undefined;
    await act(async () => {
      got = await result.current.send("home");
    });
    expect(got).toBe("sent");
    expect(mockCommandDevice).toHaveBeenCalledWith("dev_1", "home");
    expect(result.current.via).toBe("internet");
  });

  it("sends through the cloud when the link drops mid-session", async () => {
    const { result } = await renderHook(() => useScreenLink("dev_1", true));
    await act(async () => result.current.open());
    await waitFor(() => expect(result.current.via).toBe("nearby"));
    await act(async () => mockScreen.disconnect());
    expect(result.current.via).toBe("internet");
    mockFind.mockRejectedValueOnce(new Error("not nearby"));
    await act(async () => {
      await result.current.send("back");
    });
    expect(mockCommandDevice).toHaveBeenCalledWith("dev_1", "back");
  });

  it("reports a queued command for an offline screen", async () => {
    mockAllowed = false;
    mockCommandDevice.mockResolvedValue("queued");
    const { result } = await renderHook(() => useScreenLink("dev_1", false));
    await act(async () => result.current.open());
    let got: string | undefined;
    await act(async () => {
      got = await result.current.send("wake");
    });
    expect(got).toBe("queued");
    expect(mockFind).not.toHaveBeenCalled();
  });

  it("lets the screen go when closed, and after a minute idle", async () => {
    const { result } = await renderHook(() => useScreenLink("dev_1", true));
    await act(async () => result.current.open());
    await waitFor(() => expect(result.current.via).toBe("nearby"));
    await act(async () => {
      jest.advanceTimersByTime(IDLE_MS + 1);
    });
    expect(result.current.via).toBe("internet");
    expect(mockScreen.connected).toBe(false);

    mockScreen = new FakeScreen({ grant: "owner-grant", owner: {} });
    await act(async () => {
      await result.current.send("ok"); // through the cloud, while it finds the screen again
    });
    await waitFor(() => expect(result.current.via).toBe("nearby"));
    await act(async () => result.current.close());
    expect(result.current.via).toBe("internet");
    expect(mockScreen.connected).toBe(false);
  });
});
