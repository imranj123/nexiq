import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  jest,
} from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { FakeScreen } from "../ble/testing/fake-screen";

class MockApiError extends Error {
  constructor(
    readonly status: number,
    message = "",
  ) {
    super(message);
  }
}

const mockApi = {
  createClaimIntent:
    jest.fn<
      () => Promise<{ id: string; intent: string; expires_at: string }>
    >(),
  getClaimIntent: jest.fn<(id: string) => Promise<Record<string, unknown>>>(),
  createSetupGrant:
    jest.fn<
      (
        device: string,
        nonce: string,
      ) => Promise<{ grant: string; expires_at: string }>
    >(),
  claimDevice:
    jest.fn<
      (
        code: string,
        name?: string,
      ) => Promise<{ device: { id: string; name: string } }>
    >(),
};
jest.mock("@/lib/api", () => ({
  ...mockApi,
  ApiError: MockApiError,
  LocalError: MockApiError,
}));
jest.mock("../../../modules/nexiq-wifi", () => ({ canJoin: false }));
jest.mock("expo-device", () => ({ deviceName: "Ada's iPhone" }));
jest.mock("@/lib/ble/permissions", () => ({
  ensureBluetooth: async () => true,
}));

let mockScreen: FakeScreen;
const mockRadio = {
  connectRadio: jest.fn(async (_id: string) => mockScreen.transport()),
  scanForScreens: jest.fn((_l: unknown) => () => {}),
};
jest.mock("@/lib/ble/radio", () => ({
  hasRadio: true,
  randomBytes: (n: number) => crypto.getRandomValues(new Uint8Array(n)),
  radioState: () => "poweredOn",
  pickScreen: async () => "radio-1",
  connectRadio: (id: string) => mockRadio.connectRadio(id),
  scanForScreens: (l: unknown) => mockRadio.scanForScreens(l),
}));

// Loaded after the mocks it depends on.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- jest.mock factories run on first require
const { useBleSetup } =
  require("../use-ble-setup") as typeof import("../use-ble-setup");

beforeEach(() => {
  // The fake screen answers in microtasks; only timers are faked.
  jest.useFakeTimers({
    doNotFake: ["queueMicrotask", "nextTick", "setImmediate"],
  });
  for (const fn of Object.values(mockApi)) fn.mockReset();
  mockRadio.connectRadio.mockClear();
  mockApi.createClaimIntent.mockResolvedValue({
    id: "ci_1",
    intent: "intent-token-0123456789",
    expires_at: "2030-01-01T00:00:00Z",
  });
  mockApi.createSetupGrant.mockRejectedValue(
    new MockApiError(404, "not expected"),
  );
  mockApi.getClaimIntent.mockResolvedValue({ status: "pending" });
});

afterEach(() => {
  jest.useRealTimers();
});

describe("useBleSetup", () => {
  it("restores recovery Wi-Fi without claiming its temporary identity", async () => {
    mockScreen = new FakeScreen({ recovery: true });
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    expect(mockApi.createSetupGrant).not.toHaveBeenCalled();
    await act(() => result.current.confirm());
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(() => result.current.join("Venue", "hunter22"));
    expect(mockScreen.requests.find((r) => r.op === "provision")?.body).toEqual(
      { wifi: { ssid: "Venue", psk: "hunter22" } },
    );
    await act(async () => {
      mockScreen.status({ state: "online" });
    });
    await waitFor(() => expect(result.current.step).toBe("recovery-ready"));
    expect(mockApi.getClaimIntent).not.toHaveBeenCalled();
    expect(result.current.paired).toBeNull();
  });

  it("sets up a pre-assigned screen with no code", async () => {
    mockScreen = new FakeScreen({ grant: "grant-token" });
    mockApi.createSetupGrant.mockResolvedValue({
      grant: "grant-token",
      expires_at: "2030-01-01T00:00:00Z",
    });
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    expect(mockApi.createSetupGrant).toHaveBeenCalledWith(
      mockScreen.id,
      expect.any(String),
    );
    expect(result.current.code).toBe("");
    await waitFor(() =>
      expect(result.current.networks.map((n) => n.ssid)).toEqual([
        "Venue",
        "Guest",
      ]),
    );

    await act(() => result.current.join("Venue", "hunter22"));
    expect(result.current.step).toBe("joining");
    const provision = mockScreen.requests.find((r) => r.op === "provision");
    expect(provision?.body).toMatchObject({
      wifi: { ssid: "Venue", psk: "hunter22" },
      claim_intent: "intent-token-0123456789",
    });

    mockApi.getClaimIntent.mockResolvedValue({
      status: "claimed",
      device: { id: "dev_1", name: "Lobby" },
    });
    await act(async () => {
      jest.advanceTimersByTime(3000);
    });
    await waitFor(() => expect(result.current.step).toBe("done"));
    expect(result.current.paired).toEqual({ id: "dev_1", name: "Lobby" });
  });

  it("asks to compare the code for any other screen", async () => {
    mockScreen = new FakeScreen();
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    expect(result.current.code).toBe(mockScreen.code);
    await act(() => result.current.confirm());
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    expect(mockScreen.authorized).toBe(true);
  });

  it("starts over when the codes differ", async () => {
    mockScreen = new FakeScreen();
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    await act(() => result.current.reject());
    expect(result.current.step).toBe("find");
    expect(result.current.error).toMatch(/didn't match/);
    expect(mockScreen.requests.some((r) => r.op === "networks")).toBe(false);
  });

  it("recovers from a wrong Wi-Fi password without starting over", async () => {
    mockScreen = new FakeScreen();
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    await act(() => result.current.confirm());
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(() => result.current.join("Venue", "wrong"));
    expect(result.current.step).toBe("joining");
    await act(async () =>
      mockScreen.status({ state: "failed", error: "wifi_join_failed" }),
    );
    expect(result.current.step).toBe("wifi");
    expect(result.current.error).toMatch(/password/);
    await act(() => result.current.join("Venue", "right"));
    expect(result.current.step).toBe("joining");
    expect(
      mockScreen.requests.filter((r) => r.op === "provision"),
    ).toHaveLength(2);
  });

  it("falls back to the pairing code when the claim is rejected", async () => {
    mockScreen = new FakeScreen();
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    await act(() => result.current.confirm());
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(() => result.current.join("Venue", "pw"));
    await act(async () =>
      mockScreen.status({ state: "online", claim_rejected: "wrong_org" }),
    );
    expect(result.current.step).toBe("pair");
    expect(result.current.error).toMatch(/another organization/);
  });

  it("keeps following the cloud when the screen leaves Bluetooth while joining", async () => {
    mockScreen = new FakeScreen();
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    await act(() => result.current.confirm());
    await waitFor(() => expect(result.current.step).toBe("wifi"));
    await act(() => result.current.join("Venue", "pw"));
    await act(async () => mockScreen.disconnect());
    expect(result.current.step).toBe("joining");
  });

  it("goes back to looking when the link drops before joining", async () => {
    mockScreen = new FakeScreen();
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() => expect(result.current.step).toBe("confirm"));
    await act(async () => mockScreen.disconnect());
    expect(result.current.step).toBe("find");
    expect(result.current.error).toMatch(/lost/);
  });

  it("refuses a screen that's already claimed", async () => {
    mockScreen = new FakeScreen({ claimed: true });
    const { result } = await renderHook(() => useBleSetup("radio-1"));
    await waitFor(() =>
      expect(result.current.error).toMatch(/already in a fleet/),
    );
    expect(result.current.step).toBe("find");
  });

  it("lists screens it hears, strongest first", async () => {
    let hear: ((f: unknown) => void) | undefined;
    mockRadio.scanForScreens.mockImplementation((l) => {
      hear = l as (f: unknown) => void;
      return () => {};
    });
    const { result } = await renderHook(() => useBleSetup());
    await waitFor(() => expect(hear).toBeDefined());
    await act(async () => {
      hear!({
        id: "a",
        name: "NEXIQ-AAAA",
        rssi: -80,
        service: "setup",
        data: "",
      });
      hear!({
        id: "b",
        name: "NEXIQ-BBBB",
        rssi: -50,
        service: "setup",
        data: "",
      });
      hear!({
        id: "a",
        name: "NEXIQ-AAAA",
        rssi: -60,
        service: "setup",
        data: "",
      });
    });
    expect(result.current.nearby.map((s) => [s.id, s.rssi])).toEqual([
      ["b", -50],
      ["a", -60],
    ]);
  });
});
