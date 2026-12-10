import { Platform } from "react-native";
import { act, renderHook } from "@testing-library/react-native";
import { expect, it, jest } from "@jest/globals";
import { useRefresh } from "../use-refresh";
import { haptic } from "@/lib/haptics";

jest.mock("@/lib/haptics", () => ({ haptic: jest.fn() }));
it.each(["android", "ios"] as const)("%s owns its refresh cue correctly and fences repeated pulls", async (platform) => {
  const original = Platform.OS;
  Object.defineProperty(Platform, "OS", { configurable: true, value: platform });
  jest.clearAllMocks();
  jest.useFakeTimers();
  let complete!: () => void;
  const load = jest.fn(
    () =>
      new Promise<void>((resolve) => {
        complete = resolve;
      }),
  );
  const view = await renderHook(() => useRefresh(load));
  let refresh!: Promise<void>;
  await act(async () => {
    refresh = view.result.current.onRefresh();
    await view.result.current.onRefresh();
  });
  expect(load).toHaveBeenCalledTimes(1);
  if (platform === "android") expect(haptic).toHaveBeenCalledWith("refresh");
  expect(haptic).toHaveBeenCalledTimes(platform === "android" ? 1 : 0);
  expect(view.result.current.refreshing).toBe(true);
  await act(async () => {
    complete();
    await Promise.resolve();
    await jest.runAllTimersAsync();
    await refresh;
  });
  expect(view.result.current.refreshing).toBe(false);
  await view.unmount();
  Object.defineProperty(Platform, "OS", { configurable: true, value: original });
  jest.useRealTimers();
});
