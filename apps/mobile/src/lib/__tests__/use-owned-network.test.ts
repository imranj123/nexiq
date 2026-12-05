import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import {
  act,
  cleanup,
  renderHook,
  waitFor,
} from "@testing-library/react-native";
import { useOwnedNetwork } from "../use-owned-network";

const mockCall = jest.fn<(op: string, body?: unknown) => Promise<unknown>>();
const mockClose = jest.fn();
const mockApprove = jest.fn<() => Promise<void>>();
jest.mock("@/lib/api", () => ({ getDevice: async () => ({ name: "Lobby" }) }));
jest.mock("@/lib/ble/owner", () => ({
  connectOwner: async () => ({
    session: {
      call: (op: string, body?: unknown) => mockCall(op, body),
      close: () => mockClose(),
    },
    info: { device_id: "dev_1", management: { required: true } },
  }),
}));
jest.mock("@/lib/ble/management", () => ({
  authorizeBleManagement: (..._args: unknown[]) => mockApprove(),
}));
beforeEach(() => {
  mockCall.mockReset().mockResolvedValue({ ok: true });
  mockApprove.mockReset().mockResolvedValue();
  mockClose.mockClear();
});
afterEach(cleanup);
it("changes Wi-Fi only after explicit save and separate management approval", async () => {
  const order: string[] = [];
  mockApprove.mockImplementation(async () => {
    order.push("approve");
  });
  mockCall.mockImplementation(async (op) => {
    order.push(op);
    return { ok: true };
  });
  const { result, unmount } = await renderHook(() =>
    useOwnedNetwork("dev_1", true),
  );
  await waitFor(() => expect(result.current.connected).toBe(true));
  expect(mockApprove).not.toHaveBeenCalled();
  expect(mockCall).not.toHaveBeenCalled();
  await act(() => {
    result.current.setSSID("Venue");
    result.current.setPassword("secret123");
  });
  await act(async () => {
    await result.current.save();
  });
  expect(order).toEqual(["approve", "wifi"]);
  expect(mockCall).toHaveBeenCalledWith("wifi", {
    ssid: "Venue",
    psk: "secret123",
  });
  expect(result.current.done).toBe(true);
  await unmount();
  expect(mockClose).toHaveBeenCalled();
});
it("does not send Wi-Fi credentials when management approval fails", async () => {
  mockApprove.mockRejectedValue(new Error("Approval expired"));
  const { result } = await renderHook(() => useOwnedNetwork("dev_1", true));
  await waitFor(() => expect(result.current.connected).toBe(true));
  await act(() => result.current.setSSID("Venue"));
  await act(async () => {
    await result.current.save();
  });
  expect(mockCall).not.toHaveBeenCalled();
  expect(result.current.error).toBe("Approval expired");
});
it("does not connect when the signed-in role cannot approve management", async () => {
  const { result } = await renderHook(() => useOwnedNetwork("dev_1", false));
  expect(result.current.connected).toBe(false);
  await act(async () => {
    await result.current.save();
  });
  expect(mockApprove).not.toHaveBeenCalled();
});
