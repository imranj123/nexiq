import { beforeEach, expect, it, jest } from "@jest/globals";
import { AppState, Platform } from "react-native";
import * as Haptics from "expo-haptics";
import { requireOptionalNativeModule } from "expo-modules-core";
import { haptic, withHaptic, performWithFeedback, type HapticCue } from "../haptics";

jest.mock("react-native", () => ({ AppState: { currentState: "active" }, Platform: { OS: "ios", Version: 27 } }));
jest.mock("expo-haptics", () => ({
  selectionAsync: jest.fn(async () => {}),
  impactAsync: jest.fn(async () => {}),
  notificationAsync: jest.fn(async () => {}),
  performAndroidHapticsAsync: jest.fn(async () => {}),
  ImpactFeedbackStyle: { Soft: "soft", Light: "light", Medium: "medium", Rigid: "rigid" },
  NotificationFeedbackType: { Success: "success", Error: "error" },
  AndroidHaptics: {
    Gesture_Start: "gesture-start", Toggle_On: "toggle-on", Toggle_Off: "toggle-off",
    Context_Click: "context-click", Segment_Tick: "segment-tick", Clock_Tick: "clock-tick",
    Confirm: "confirm", Reject: "reject", Long_Press: "long-press",
  },
}));
// expo's lazy global fetch can load ExpoFetchModule after the tests, which
// needs requireNativeModule and the two classes FetchResponse and fetch use.
jest.mock("expo-modules-core", () => ({
  requireOptionalNativeModule: jest.fn(() => ({})),
  requireNativeModule: jest.fn(() => ({ NativeRequest: class {}, NativeResponse: class {} })),
}));

let time = 0;
jest.spyOn(Date, "now").mockImplementation(() => time);
beforeEach(() => {
  jest.clearAllMocks();
  time += 10_000;
  Object.assign(Platform, { OS: "ios", Version: 27 });
  AppState.currentState = "active";
  jest.mocked(requireOptionalNativeModule).mockReturnValue({});
});

it("deduplicates repeated cues without swallowing a distinct immediate outcome", () => {
  haptic("press");
  time += 10;
  haptic("press");
  haptic("success");
  expect(Haptics.impactAsync).toHaveBeenCalledTimes(1);
  expect(Haptics.notificationAsync).toHaveBeenCalledWith("success");
  time += 70;
  haptic("press");
  expect(Haptics.impactAsync).toHaveBeenCalledTimes(2);
});

it("uses distinct native iOS impacts, selection and notification patterns", () => {
  haptic("press");
  haptic("refresh");
  haptic("longPress");
  expect(jest.mocked(Haptics.impactAsync).mock.calls).toEqual([["soft"], ["light"], ["medium"]]);
  haptic("selection");
  haptic("toggleOn");
  haptic("toggleOff");
  expect(Haptics.selectionAsync).toHaveBeenCalledTimes(3);
  haptic("success");
  haptic("error");
  expect(jest.mocked(Haptics.notificationAsync).mock.calls).toEqual([["success"], ["error"]]);
});

it.each([
  [34, "selection", "segment-tick"], [33, "selection", "clock-tick"],
  [34, "toggleOn", "toggle-on"], [33, "toggleOn", "context-click"],
  [34, "toggleOff", "toggle-off"], [30, "success", "confirm"],
  [30, "error", "reject"], [29, "success", "context-click"],
  [29, "error", "long-press"], [30, "refresh", "gesture-start"],
  [29, "refresh", "context-click"], [34, "longPress", "long-press"],
] as [number, HapticCue, string][])("Android %s maps %s to a supported native effect", (version, cue, expected) => {
  Object.assign(Platform, { OS: "android", Version: version });
  haptic(cue);
  expect(Haptics.performAndroidHapticsAsync).toHaveBeenCalledWith(expected);
  expect(Haptics.impactAsync).not.toHaveBeenCalled();
});

it("skips background, web and absent native clients", () => {
  AppState.currentState = "background";
  haptic();
  AppState.currentState = "active";
  Object.assign(Platform, { OS: "web" });
  haptic();
  Object.assign(Platform, { OS: "ios" });
  jest.mocked(requireOptionalNativeModule).mockReturnValue(null);
  haptic();
  expect(Haptics.impactAsync).not.toHaveBeenCalled();
});

it("preserves arguments, synchronous return values and the original promise", async () => {
  const action = jest.fn((value: number) => value + 1);
  expect(withHaptic(action)(2)).toBe(3);
  expect(action).toHaveBeenCalledWith(2);
  const result = Promise.resolve("saved");
  expect(withHaptic(() => result)()).toBe(result);
  expect(() => withHaptic(() => { throw new Error("failed"); })()).toThrow("failed");
});

it("reports outcomes only after the user operation settles, preserving results and failures", async () => {
  let finish!: (value: string) => void;
  const work = performWithFeedback(() => new Promise<string>(resolve => { finish = resolve; }));
  expect(Haptics.notificationAsync).not.toHaveBeenCalled();
  finish("saved");
  await expect(work).resolves.toBe("saved");
  expect(Haptics.notificationAsync).toHaveBeenLastCalledWith("success");
  const failure = new Error("offline");
  await expect(performWithFeedback(async () => { throw failure; })).rejects.toBe(failure);
  expect(Haptics.notificationAsync).toHaveBeenLastCalledWith("error");
});
