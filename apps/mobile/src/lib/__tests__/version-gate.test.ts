import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { renderHook, waitFor } from "@testing-library/react-native";

const mockGetMeta = jest.fn<() => Promise<Record<string, unknown>>>();
jest.mock("@/lib/api", () => ({ getMeta: () => mockGetMeta() }));
const mockApp = { nativeApplicationVersion: "1.3.0" as string | null };
jest.mock("expo-application", () => mockApp);

// Loaded after the mocks it depends on.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- jest.mock factories run on first require
const { olderThan, useVersionGate } = require("../version-gate") as typeof import("../version-gate");

// jest-expo runs as iOS.
const meta = (ios: Record<string, string>) => ({ api_version: "1.0.0", mobile: { ios, android: {} } });

beforeEach(() => {
  mockGetMeta.mockReset();
  mockApp.nativeApplicationVersion = "1.3.0";
});

describe("olderThan", () => {
  it("compares versions part by part", () => {
    expect(olderThan("1.3.0", "1.4")).toBe(true);
    expect(olderThan("1.10.0", "1.9.9")).toBe(false);
    expect(olderThan("1.4", "1.4.0")).toBe(false);
    expect(olderThan("2.0.0", "10.0.0")).toBe(true);
  });
});

describe("useVersionGate", () => {
  it("asks for an update below the minimum", async () => {
    mockGetMeta.mockResolvedValue(meta({ minimum: "1.4.0", store_url: "https://apps.apple.test/nexiq" }));
    const { result } = await renderHook(() => useVersionGate());
    await waitFor(() => expect(result.current).toEqual({ outdated: true, storeUrl: "https://apps.apple.test/nexiq" }));
  });

  it("carries on at or above it, with no minimum, and offline", async () => {
    mockGetMeta.mockResolvedValueOnce(meta({ minimum: "1.3" }));
    const at = await renderHook(() => useVersionGate());
    await waitFor(() => expect(mockGetMeta).toHaveBeenCalled());
    expect(at.result.current.outdated).toBe(false);

    mockGetMeta.mockResolvedValueOnce(meta({}));
    const none = await renderHook(() => useVersionGate());
    await waitFor(() => expect(mockGetMeta).toHaveBeenCalledTimes(2));
    expect(none.result.current.outdated).toBe(false);

    mockGetMeta.mockRejectedValueOnce(new Error("offline"));
    const offline = await renderHook(() => useVersionGate());
    await waitFor(() => expect(mockGetMeta).toHaveBeenCalledTimes(3));
    expect(offline.result.current.outdated).toBe(false);
  });
});
