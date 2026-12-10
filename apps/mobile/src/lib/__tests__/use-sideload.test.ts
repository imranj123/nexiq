import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  jest,
} from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";

import type { Sideload } from "@/lib/api";
import type { SideloadIO } from "../sideload";

const mockApi = {
  authorizeSetupManagement: jest.fn<(...args: unknown[]) => Promise<void>>(),
  getDeviceUpdate: jest.fn<(id: string) => Promise<Record<string, unknown>>>(),
  getSetupInfo: jest.fn<() => Promise<Record<string, unknown>>>(),
  openSetupSession:
    jest.fn<(pin: string) => Promise<{ token: string; expires_at: string }>>(),
  getScreenOtaStatus:
    jest.fn<(token: string) => Promise<{ phase: string; error?: string }>>(),
};

class MockLocalError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly code?: string,
  ) {
    super(message);
  }
}

jest.mock("@/lib/api", () => ({ ...mockApi, LocalError: MockLocalError }));
jest.mock("expo-file-system", () => ({
  File: class {},
  Directory: class {},
  Paths: {},
}));

const mockWifi = {
  joinSetupNetwork: jest.fn<(ssid: string, psk: string) => Promise<void>>(),
  leaveSetupNetwork: jest.fn<() => Promise<void>>(),
};
jest.mock("../../../modules/nexiq-wifi", () => ({
  canJoin: true,
  ...mockWifi,
}));

// Loaded after the mocks it depends on.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- jest.mock factories run on first require
const { useSideload } =
  require("../use-sideload") as typeof import("../use-sideload");

const release = {
  id: "r1",
  version: "2026.10.0",
  sha256: "a".repeat(64),
  size: 10,
};
const info = {
  device_id: "dev",
  name: "Lobby",
  version: "1.0.0",
  claimed: true,
  online: false,
  provision: { state: "idle" },
};

/** A screen that stores chunks of 4 bytes, in order. */
function fakeIO(): SideloadIO & { downloaded: string[] } {
  let received = 0;
  const state = (): Sideload => ({
    id: "up1",
    sha256: release.sha256,
    size: release.size,
    version: release.version,
    chunk_size: 4,
    received_bytes: received,
    next_chunk: Math.floor(received / 4),
  });
  const downloaded: string[] = [];
  return {
    downloaded,
    download: async (url) => {
      downloaded.push(url);
      return "file:///bundle";
    },
    readPart: async (_uri, start, length) =>
      new ArrayBuffer(Math.min(length, release.size - start)),
    start: async () => state(),
    get: async () => state(),
    put: async (_t, _id, _n, body) => {
      received += body.byteLength;
      return state();
    },
    install: async () => ({ phase: "verifying" }),
  };
}

beforeEach(() => {
  jest.useFakeTimers();
  for (const fn of [...Object.values(mockApi), ...Object.values(mockWifi)])
    fn.mockReset();
  mockApi.getDeviceUpdate.mockResolvedValue({
    can_update: true,
    available: release,
    download_url: "https://s3/bundle",
  });
  mockApi.getSetupInfo.mockResolvedValue(info);
  mockApi.authorizeSetupManagement.mockResolvedValue();
  mockApi.openSetupSession.mockResolvedValue({
    token: "sess",
    expires_at: "2030-01-01T00:00:00Z",
  });
  mockWifi.joinSetupNetwork.mockResolvedValue();
  mockWifi.leaveSetupNetwork.mockResolvedValue();
});

afterEach(() => {
  jest.useRealTimers();
});

describe("useSideload", () => {
  it("downloads, carries the bundle to the screen, and follows the install", async () => {
    const io = fakeIO();
    const { result } = await renderHook(() => useSideload("dev", io));
    await waitFor(() => expect(result.current.step).toBe("connect"));
    expect(io.downloaded).toEqual(["https://s3/bundle"]);

    await act(async () => {
      result.current.setLink({
        ssid: "NEXIQ-GH2J",
        psk: "K7M2QX9D4TRA",
        pin: "482910",
      });
    });
    mockApi.getScreenOtaStatus
      .mockResolvedValueOnce({ phase: "installing" })
      .mockResolvedValue({ phase: "reboot_pending" });
    await act(async () => {
      const run = result.current.start();
      await jest.advanceTimersByTimeAsync(7000);
      await run;
    });
    expect(result.current.error).toBe("");
    expect(mockWifi.joinSetupNetwork).toHaveBeenCalledWith(
      "NEXIQ-GH2J",
      "K7M2QX9D4TRA",
    );
    expect(mockApi.openSetupSession).toHaveBeenCalledWith("482910");
    expect(mockApi.authorizeSetupManagement).toHaveBeenCalledWith(
      "sess",
      info,
      "",
    );
    expect(result.current.sent).toBe(10);
    expect(result.current.step).toBe("done");
    expect(mockWifi.leaveSetupNetwork).toHaveBeenCalled();
  });

  it("refuses a different screen's network", async () => {
    const io = fakeIO();
    const { result } = await renderHook(() => useSideload("other", io));
    await waitFor(() => expect(result.current.step).toBe("connect"));
    await act(async () => {
      result.current.setLink({ pin: "482910" });
    });
    await act(async () => {
      await result.current.start();
    });
    expect(result.current.error).toContain("Lobby");
    expect(mockApi.openSetupSession).not.toHaveBeenCalled();
    expect(result.current.step).toBe("connect");
  });

  it("says so when the screen can't install it", async () => {
    const io = fakeIO();
    const { result } = await renderHook(() => useSideload("dev", io));
    await waitFor(() => expect(result.current.step).toBe("connect"));
    await act(async () => {
      result.current.setLink({ pin: "482910" });
    });
    mockApi.getScreenOtaStatus.mockResolvedValue({
      phase: "failed",
      error: "checksum_mismatch",
    });
    await act(async () => {
      const run = result.current.start();
      await jest.advanceTimersByTimeAsync(4000);
      await run;
    });
    expect(result.current.error).toContain("checksum_mismatch");
    expect(result.current.step).toBe("connect");
  });

  it("has nothing to carry when the screen is up to date", async () => {
    mockApi.getDeviceUpdate.mockResolvedValue({ can_update: true });
    const io = fakeIO();
    const { result } = await renderHook(() => useSideload("dev", io));
    await waitFor(() => expect(result.current.error).toContain("no update"));
    expect(result.current.step).toBe("fetch");
  });
});
