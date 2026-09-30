import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";

const mockApi = {
  createClaimIntent: jest.fn<() => Promise<{ id: string; intent: string; expires_at: string }>>(),
  getClaimIntent: jest.fn<(id: string) => Promise<Record<string, unknown>>>(),
  getSetupInfo: jest.fn<() => Promise<Record<string, unknown>>>(),
  openSetupSession: jest.fn<(pin: string) => Promise<{ token: string; expires_at: string }>>(),
  listSetupNetworks: jest.fn<(token: string) => Promise<{ ssid: string; signal: number; security: string }[]>>(),
  provisionScreen: jest.fn<(token: string, req: Record<string, unknown>) => Promise<{ state: string }>>(),
  claimDevice: jest.fn<(code: string, name?: string) => Promise<{ device: { id: string; name: string } }>>(),
};

class MockLocalError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly code?: string,
    readonly retryAfter?: string | null,
  ) {
    super(message);
  }
}

jest.mock("@/lib/api", () => ({ ...mockApi, LocalError: MockLocalError, LOCAL_API: "http://192.168.4.1:8080" }));

const mockWifi = {
  joinSetupNetwork: jest.fn<(ssid: string, psk: string) => Promise<void>>(),
  leaveSetupNetwork: jest.fn<() => Promise<void>>(),
};
jest.mock("../../../modules/nexiq-wifi", () => ({ canJoin: true, ...mockWifi }));

// Loaded after the mocks it depends on.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- jest.mock factories run on first require
const { parseSetupLink, usePairing } = require("../use-pairing") as typeof import("../use-pairing");

const link = { ssid: "NEXIQ-GH2J", psk: "K7M2QX9D4TRA", pin: "482910" };
const info = { device_id: "dev", name: "Lobby", version: "1.0.0", claimed: false, online: false, provision: { state: "idle" } };

beforeEach(() => {
  jest.useFakeTimers();
  for (const fn of [...Object.values(mockApi), ...Object.values(mockWifi)]) fn.mockReset();
  mockApi.createClaimIntent.mockResolvedValue({ id: "ci_1", intent: "intent-token-0123456789", expires_at: "2030-01-01T00:00:00Z" });
  mockApi.getSetupInfo.mockResolvedValue(info);
  mockApi.openSetupSession.mockResolvedValue({ token: "sess", expires_at: "2030-01-01T00:00:00Z" });
  mockApi.listSetupNetworks.mockResolvedValue([
    { ssid: "Guest", signal: 40, security: "WPA2" },
    { ssid: "Venue", signal: 80, security: "WPA2" },
  ]);
  mockApi.provisionScreen.mockResolvedValue({ state: "connecting" });
  mockWifi.joinSetupNetwork.mockResolvedValue();
  mockWifi.leaveSetupNetwork.mockResolvedValue();
});

afterEach(() => {
  jest.useRealTimers();
});

describe("parseSetupLink", () => {
  it("reads the TV's QR code", () => {
    expect(parseSetupLink({ ssid: "NEXIQ-GH2J", psk: "K7M2", pin: "482910", device: "dev" })).toEqual({
      ssid: "NEXIQ-GH2J",
      psk: "K7M2",
      pin: "482910",
      device: "dev",
    });
    expect(parseSetupLink({ ssid: ["A"], psk: ["B"], pin: ["1"] })?.ssid).toBe("A");
    expect(parseSetupLink({ ssid: "A", pin: "1" })).toBeNull();
  });
});

describe("usePairing", () => {
  it("connects from a setup link, provisions, and follows the claim", async () => {
    const { result } = await renderHook(() => usePairing(link));
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    expect(mockApi.createClaimIntent).toHaveBeenCalled();
    expect(mockWifi.joinSetupNetwork).toHaveBeenCalledWith("NEXIQ-GH2J", "K7M2QX9D4TRA");
    expect(mockApi.openSetupSession).toHaveBeenCalledWith("482910");
    expect(result.current.networks.map((n) => n.ssid)).toEqual(["Venue", "Guest"]);
    expect(result.current.status?.name).toBe("Lobby");

    await act(async () => {
      await result.current.join("Venue", "correct horse");
    });
    expect(mockApi.provisionScreen).toHaveBeenCalledWith("sess", {
      wifi: { ssid: "Venue", psk: "correct horse" },
      claim_intent: "intent-token-0123456789",
      timezone: expect.any(String),
    });
    expect(result.current.step).toBe("joining");

    mockApi.getClaimIntent
      .mockResolvedValueOnce({ id: "ci_1", status: "pending" })
      .mockResolvedValue({ id: "ci_1", status: "claimed", device: { id: "dev", name: "Lobby" } });
    await act(async () => {
      await jest.advanceTimersByTimeAsync(3000); // hand off: leave the setup network
      await jest.advanceTimersByTimeAsync(6100); // two checks
    });
    expect(mockWifi.leaveSetupNetwork).toHaveBeenCalled();
    expect(result.current.step).toBe("done");
    expect(result.current.paired).toEqual({ id: "dev", name: "Lobby" });
  });

  it("falls back to the code when the claim is rejected", async () => {
    const { result } = await renderHook(() => usePairing(link));
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(async () => {
      await result.current.join("Venue");
    });
    mockApi.getClaimIntent.mockResolvedValue({ id: "ci_1", status: "rejected", reason: "wrong_org" });
    await act(async () => {
      await jest.advanceTimersByTimeAsync(6000);
    });
    expect(result.current.step).toBe("pair");
    expect(result.current.error).toMatch(/another organization/);

    mockApi.claimDevice.mockResolvedValue({ device: { id: "dev", name: "Lobby" } });
    await act(async () => {
      await result.current.pair("ABCD-EFGH", "Lobby");
    });
    expect(mockApi.claimDevice).toHaveBeenCalledWith("ABCD-EFGH", "Lobby");
    expect(result.current.step).toBe("done");
  });

  it("says when the plan has no room for the screen", async () => {
    const { result } = await renderHook(() => usePairing(link));
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(async () => {
      await result.current.join("Venue");
    });
    mockApi.getClaimIntent.mockResolvedValue({ id: "ci_1", status: "rejected", reason: "plan_limit" });
    await act(async () => {
      await jest.advanceTimersByTimeAsync(6000);
    });
    expect(result.current.step).toBe("pair");
    expect(result.current.error).toMatch(/no room for another screen/);
  });

  it("explains a wrong PIN and a screen it can't reach", async () => {
    const { result } = await renderHook(() => usePairing());
    expect(result.current.step).toBe("connect");
    await act(async () => {
      await result.current.connect();
    });
    expect(result.current.error).toMatch(/PIN/);

    await act(async () => result.current.setLink(link));
    mockApi.openSetupSession.mockRejectedValueOnce(new MockLocalError(401, "nope", "wrong_pin"));
    await act(async () => {
      await result.current.connect();
    });
    expect(result.current.error).toBe("That PIN doesn't match the one on the screen.");
    expect(result.current.step).toBe("connect");

    mockApi.openSetupSession.mockRejectedValueOnce(new MockLocalError(429, "locked", "locked", "30"));
    await act(async () => {
      await result.current.connect();
    });
    expect(result.current.error).toMatch(/30 seconds/);

    mockApi.getSetupInfo.mockRejectedValueOnce(new Error("timeout"));
    await act(async () => {
      await result.current.connect();
    });
    expect(result.current.unreachable).toBe(true);
    expect(result.current.error).toMatch(/Can't reach the screen/);
    expect(mockApi.createClaimIntent).toHaveBeenCalledTimes(1); // minted once, reused
  });

  it("pairs by code when no claim intent could be made", async () => {
    mockApi.createClaimIntent.mockRejectedValue(new Error("offline"));
    const { result } = await renderHook(() => usePairing(link));
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(async () => {
      await result.current.join("Venue", "pw");
    });
    expect(mockApi.provisionScreen.mock.calls[0][1].claim_intent).toBeUndefined();
    await act(async () => {
      await jest.advanceTimersByTimeAsync(3000);
    });
    expect(result.current.step).toBe("pair");
  });
});
