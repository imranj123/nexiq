import { expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { AccessibilityInfo } from "react-native";
import { useAccessibilityPreferences } from "../use-accessibility-preferences";

it("follows live accessibility changes and unsubscribes when the view leaves", async () => {
  const listeners = new Map<string, (value: boolean) => void>();
  const remove = jest.fn();
  jest.spyOn(AccessibilityInfo, "isReduceMotionEnabled").mockResolvedValue(false);
  jest.spyOn(AccessibilityInfo, "isReduceTransparencyEnabled").mockResolvedValue(false);
  jest.spyOn(AccessibilityInfo, "addEventListener").mockImplementation((name, listener) => {
    listeners.set(name, listener);
    return { remove };
  });
  const { result, unmount } = await renderHook(useAccessibilityPreferences);
  expect(result.current).toEqual({ reducedMotion: false, reducedTransparency: false });
  await act(() => {
    listeners.get("reduceMotionChanged")!(true);
    listeners.get("reduceTransparencyChanged")!(true);
  });
  expect(result.current).toEqual({ reducedMotion: true, reducedTransparency: true });
  await unmount();
  expect(remove).toHaveBeenCalledTimes(2);
  jest.restoreAllMocks();
});
