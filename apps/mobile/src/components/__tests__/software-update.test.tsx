import { act, fireEvent, render, waitFor } from "@testing-library/react-native";
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import DeviceUpdateScreen from "../../app/(app)/device-update/[id]";
import { getDevice, getDeviceUpdate, listDeviceUpdates, updateDeviceOS, type Device, type DeviceUpdate, type UpdateAttempt } from "@/lib/api";

const mockRouter = { back: jest.fn(), push: jest.fn() };
let mockReload: () => Promise<void>;
let mockInstallPress: () => void;
jest.mock("expo-router", () => ({ useLocalSearchParams: () => ({ id: "screen" }), useRouter: () => mockRouter }));
jest.mock("@/theme/palette-revision", () => ({ usePaletteRevision: () => 0 }));
jest.mock("@/lib/api", () => ({ getSession: () => null, getDevice: jest.fn(), getDeviceUpdate: jest.fn(), listDeviceUpdates: jest.fn(), updateDeviceOS: jest.fn() }));
jest.mock("@/lib/live-refresh", () => ({
  useLiveRefresh: (load: () => Promise<void>) => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports -- native factories are loaded inside the Jest mock
    const React = require("react");
    mockReload = load;
    React.useEffect(() => { void load(); }, [load]);
  },
}));
jest.mock("@/lib/haptics", () => ({ haptic: jest.fn() }));
jest.mock("@/components/m3", () => {
  // eslint-disable-next-line @typescript-eslint/no-require-imports -- native factories are loaded inside the Jest mock
  const { View, Text, Pressable } = require("react-native");
  return {
    M3Screen: ({ title, children, footer, snackbar, onRefresh, busy, refreshing }: { title: string; children: React.ReactNode; footer: React.ReactNode; snackbar?: { message: string }; onRefresh?: () => Promise<void>; busy?: boolean; refreshing?: boolean }) => <View testID="software-screen" busy={Boolean(busy || refreshing)}><Text>{title}</Text><Pressable accessibilityLabel="Refresh software" onPress={() => void onRefresh?.()}><Text>Refresh</Text></Pressable>{children}{footer}{snackbar?.message ? <Text>{snackbar.message}</Text> : null}</View>,
    M3Row: ({ title, meta, caption, onPress, actions }: { title: string; meta?: string; caption?: string; onPress?: () => void; actions?: React.ReactNode }) => <Pressable onPress={onPress}><Text>{title}</Text><Text>{meta}</Text><Text>{caption}</Text>{actions}</Pressable>,
    M3Button: ({ title, onPress, disabled }: { title: string; onPress: () => void; disabled: boolean }) => {
      if (title === "Update now") mockInstallPress = onPress;
      return <Pressable accessibilityRole="button" disabled={disabled} onPress={onPress}><Text>{title}</Text></Pressable>;
    },
    M3Section: ({ label }: { label: string }) => <Text>{label}</Text>,
    M3Banner: ({ message }: { message: string }) => <Text>{message}</Text>,
    M3Loading: ({ label }: { label: string }) => <Text>{label}</Text>,
    M3Meter: View,
    M3Empty: ({ title, body }: { title: string; body?: string }) => <View><Text>{title}</Text>{body ? <Text>{body}</Text> : null}</View>,
    M3Skeleton: () => <Text>Loading</Text>,
  };
});

const device: Device = { id: "screen", name: "Lobby", online: true, model: "Pi", capabilities: [], created_at: "2026-09-30", group_id: null, last_seen: null, layout_id: null, playlist_id: null, workspace_id: null, status: "active", tags: [], telemetry: {}, manifest_version: 1, applied_manifest_version: 1 };
const available: DeviceUpdate = { can_update: true, version: "1.0", download_url: "https://example.test/update", available: { id: "r1", version: "2.0", channel: "stable", compatible: "pi", created_at: "2026-09-30", notes: "Fixes", size: 100, status: "ready" } };
const attempt: UpdateAttempt = { offer_id: "offer", version: "2.0", phase: "offered", offered_at: "2026-09-30", updated_at: "2026-09-30" };
beforeEach(() => {
  jest.useFakeTimers();
  jest.clearAllMocks();
  jest.mocked(getDevice).mockResolvedValue(device);
  jest.mocked(getDeviceUpdate).mockResolvedValue(available);
  jest.mocked(listDeviceUpdates).mockResolvedValue([]);
});
afterEach(() => { jest.useRealTimers(); jest.restoreAllMocks(); });

it("keeps history available when no newer release exists", async () => {
  jest.mocked(getDeviceUpdate).mockResolvedValue({ can_update: true, version: "1.0" });
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText("Up to date")).toBeTruthy());
  await fireEvent.press(view.getByText("Update history"));
  expect(mockRouter.push).toHaveBeenCalledWith("/(app)/device-updates/screen");
  expect(view.queryByText("Update now")).toBeNull();
});

it("fences two rapid install taps and follows progress and the result on the same page", async () => {
  let accept!: (value: UpdateAttempt) => void;
  jest.mocked(updateDeviceOS).mockImplementation(() => new Promise((resolve) => { accept = resolve; }));
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText("Update now")).toBeTruthy());
  let finishOldCheck!: (value: DeviceUpdate) => void;
  jest.mocked(getDeviceUpdate).mockImplementationOnce(() => new Promise((resolve) => { finishOldCheck = resolve; }));
  let oldCheck!: Promise<void>;
  await act(() => { oldCheck = mockReload(); });
  // Invoke the accepted callback twice before React can update disabled state.
  const press = mockInstallPress;
  await act(() => { press(); press(); });
  expect(updateDeviceOS).toHaveBeenCalledTimes(1);
  await act(() => { accept(attempt); });
  await act(async () => { finishOldCheck(available); await oldCheck; });
  expect(mockRouter.back).not.toHaveBeenCalled();
  expect(view.getByText("Waiting for the screen to begin")).toBeTruthy();
  expect(view.queryByText("Update now")).toBeNull();
  jest.mocked(getDeviceUpdate).mockResolvedValue({ can_update: true, version: "1.0", in_progress: { ...attempt, phase: "downloading", progress: 0.4 } });
  await act(async () => { await mockReload(); });
  expect(view.getByText("Downloading · 40%")).toBeTruthy();
  jest.mocked(getDeviceUpdate).mockResolvedValue({ can_update: true, version: "2.0" });
  jest.mocked(listDeviceUpdates).mockResolvedValue([{ ...attempt, phase: "succeeded", finished_at: new Date().toISOString() }]);
  await act(async () => { await mockReload(); });
  expect(view.getByText("Updated to 2.0")).toBeTruthy();
});

it("keeps a failed start retryable", async () => {
  jest.mocked(updateDeviceOS).mockRejectedValueOnce(new Error("Connection lost")).mockResolvedValue(attempt);
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText("Update now")).toBeTruthy());
  await fireEvent.press(view.getByText("Update now"));
  await waitFor(() => expect(view.getByText("Connection lost")).toBeTruthy());
  await fireEvent.press(view.getByText("Update now"));
  await waitFor(() => expect(view.getByText("Waiting for the screen to begin")).toBeTruthy());
  expect(updateDeviceOS).toHaveBeenCalledTimes(2);
});

it("offers phone delivery offline and never offers cloud installation", async () => {
  jest.mocked(getDevice).mockResolvedValue({ ...device, online: false });
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText("Update from this phone")).toBeTruthy());
  expect(view.queryByText("Update now")).toBeNull();
  await fireEvent.press(view.getByText("Update from this phone"));
  expect(mockRouter.push).toHaveBeenCalledWith("/(app)/update/screen");
  expect(updateDeviceOS).not.toHaveBeenCalled();
});

it("shows checking feedback and preserves the last successful check time after failure", async () => {
  const checked = Date.UTC(2026, 8, 30, 15, 30);
  jest.spyOn(Date, "now").mockReturnValue(checked);
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText(/^Last checked /)).toBeTruthy());
  const timestamp = new Date(checked).toLocaleString();
  expect(view.getByText(`Last checked ${timestamp}`)).toBeTruthy();
  let reject!: (error: Error) => void;
  jest.mocked(getDeviceUpdate).mockImplementationOnce(() => new Promise((_resolve, fail) => { reject = fail; }));
  await fireEvent.press(view.getByLabelText("Refresh software"));
  expect(view.getByText("Checking for updates…")).toBeTruthy();
  expect(view.getByTestId("software-screen").props.busy).toBe(true);
  await act(async () => { reject(new Error("Couldn't check updates")); await jest.advanceTimersByTimeAsync(700); });
  expect(view.getByText(/^Last checked /)).toBeTruthy();
  expect(view.getByTestId("software-screen").props.busy).toBe(false);
  expect(view.getByText(`Last checked ${timestamp}`)).toBeTruthy();
  expect(view.getByText("Couldn't check updates")).toBeTruthy();
});

it("keeps a compatible phone-carried release visible without cloud update capability", async () => {
  jest.mocked(getDeviceUpdate).mockResolvedValue({ ...available, can_update: false });
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText("Update from this phone")).toBeTruthy());
  expect(view.getByText("2.0 available")).toBeTruthy();
  expect(view.getByText("What's new in 2.0")).toBeTruthy();
  expect(view.queryByText("Update now")).toBeNull();
  await fireEvent.press(view.getByText("Update from this phone"));
  expect(mockRouter.push).toHaveBeenCalledWith("/(app)/update/screen");
  expect(updateDeviceOS).not.toHaveBeenCalled();
});

it("rejects out-of-order checks after install acceptance", async () => {
  jest.mocked(updateDeviceOS).mockResolvedValue(attempt);
  const view = await render(<DeviceUpdateScreen />);
  await waitFor(() => expect(view.getByText("Update now")).toBeTruthy());
  await fireEvent.press(view.getByText("Update now"));
  await waitFor(() => expect(view.getByText("Waiting for the screen to begin")).toBeTruthy());
  let finishOlder!: (value: DeviceUpdate) => void;
  jest.mocked(getDeviceUpdate).mockImplementationOnce(() => new Promise((resolve) => { finishOlder = resolve; }));
  let older!: Promise<void>;
  await act(() => { older = mockReload(); });
  jest.mocked(getDeviceUpdate).mockResolvedValue({ ...available, in_progress: { ...attempt, phase: "downloading", progress: 0.4 } });
  await act(async () => { await mockReload(); });
  expect(view.getByText("Downloading · 40%")).toBeTruthy();
  await act(async () => { finishOlder(available); await older; });
  expect(view.getByText("Downloading · 40%")).toBeTruthy();
  expect(view.queryByText("Update now")).toBeNull();
});
