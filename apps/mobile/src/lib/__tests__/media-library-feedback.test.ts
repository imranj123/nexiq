import { beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import * as ImagePicker from "expo-image-picker";
import { haptic } from "../haptics";
import { UploadCancelled } from "../media-upload";
import { useMediaLibrary } from "../use-media-library";

const mockRun = jest.fn<() => Promise<void>>();
jest.mock("../haptics", () => ({ haptic: jest.fn(), performWithFeedback: (action: () => unknown) => action() }));
jest.mock("../live-refresh", () => ({ startLiveRefresh: () => () => {} }));
jest.mock("../media-preview", () => ({ toPreviewUri: () => undefined }));
jest.mock("@/components/m3/use-refresh", () => ({ useRefresh: (load: () => unknown) => ({ refreshing: false, onRefresh: load }) }));
jest.mock("../api", () => ({ ApiError: class extends Error {}, getSession: () => null, listMedia: async () => [], listFolders: async () => [] }));
jest.mock("expo-image-picker", () => ({ requestMediaLibraryPermissionsAsync: async () => ({ granted: true }), launchImageLibraryAsync: jest.fn() }));
jest.mock("../media-upload", () => ({
  UploadCancelled: class extends Error {}, pickedType: () => "image/jpeg",
  MediaUpload: class {
    size = 100; sent = 0; listener?: () => void;
    file: { name: string };
    constructor(file: { name: string }) { this.file = file; }
    run() { return mockRun(); }
  },
}));
const asset = { uri: "file:///photo.jpg", fileName: "photo.jpg", width: 100, height: 100, type: "image" as const };
beforeEach(() => {
  jest.clearAllMocks();
  mockRun.mockReset().mockResolvedValue(undefined);
  jest.mocked(ImagePicker.launchImageLibraryAsync).mockResolvedValue({ canceled: false, assets: [asset] });
});
it("emits no outcome when the photo picker is cancelled", async () => {
  jest.mocked(ImagePicker.launchImageLibraryAsync).mockResolvedValue({ canceled: true, assets: null });
  const { result } = await renderHook(() => useMediaLibrary());
  await act(() => result.current.upload("library"));
  expect(mockRun).not.toHaveBeenCalled();
  expect(haptic).not.toHaveBeenCalled();
  expect(result.current.notice).toBe("");
});
it("does not celebrate a cancelled upload", async () => {
  mockRun.mockRejectedValueOnce(new UploadCancelled());
  const { result } = await renderHook(() => useMediaLibrary());
  await act(() => result.current.upload("library"));
  expect(haptic).not.toHaveBeenCalled();
  expect(result.current.notice).toBe("");
  expect(result.current.busy).toBe(false);
});
it("counts only completed files when another upload is cancelled", async () => {
  jest.mocked(ImagePicker.launchImageLibraryAsync).mockResolvedValue({ canceled: false, assets: [asset, asset] });
  mockRun.mockRejectedValueOnce(new UploadCancelled());
  const { result } = await renderHook(() => useMediaLibrary());
  await act(() => result.current.upload("library"));
  expect(haptic).toHaveBeenCalledTimes(1);
  expect(haptic).toHaveBeenCalledWith("success");
  expect(result.current.notice).toContain("Uploaded 1 item.");
});
it("reports failure, then a distinct success after the failed upload is retried", async () => {
  mockRun.mockRejectedValueOnce(new Error("Connection lost"));
  const { result } = await renderHook(() => useMediaLibrary());
  await act(() => result.current.upload("library"));
  expect(haptic).toHaveBeenCalledWith("error");
  expect(result.current.error).toContain("Connection lost");
  expect(result.current.notice).toBe("");
  await act(() => result.current.retry());
  expect(jest.mocked(haptic).mock.calls.map(([cue]) => cue)).toEqual(["error", "success"]);
  expect(result.current.notice).toContain("Uploaded 1 item.");
  expect(result.current.error).toBe("");
});
