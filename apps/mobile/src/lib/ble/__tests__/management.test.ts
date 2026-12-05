import { expect, it, jest } from "@jest/globals";
import { authorizeBleManagement } from "../management";
import type { ScreenInfo, Session } from "../session";

const mockGrant = jest.fn<() => Promise<{ grant: string }>>();
jest.mock("@/lib/api", () => ({
  createManagementGrant: (..._args: unknown[]) => mockGrant(),
}));
const info = {
  device_id: "dev_1",
  management: { required: true },
} as ScreenInfo;
it("upgrades the same encrypted connection with a fresh, separate owner proof", async () => {
  const calls: [string, unknown][] = [];
  mockGrant.mockResolvedValue({ grant: "management.sig" });
  const session = {
    call: async (op: string, body?: unknown) => {
      calls.push([op, body]);
      return { required: true, nonce: "A".repeat(43) };
    },
  } as unknown as Session;
  await authorizeBleManagement(session, info);
  expect(calls).toEqual([
    ["management_challenge", undefined],
    ["management_approve", { grant: "management.sig" }],
  ]);
});
it("does not submit an upgrade when the owner proof is refused", async () => {
  mockGrant.mockRejectedValue(new Error("Owner access required"));
  const call = jest
    .fn<() => Promise<unknown>>()
    .mockResolvedValue({ required: true, nonce: "A".repeat(43) });
  await expect(
    authorizeBleManagement({ call } as unknown as Session, info),
  ).rejects.toThrow("Owner access required");
  expect(call).toHaveBeenCalledTimes(1);
});
it("keeps legacy screens compatible", async () => {
  const call = jest.fn();
  await authorizeBleManagement(
    { call } as unknown as Session,
    { device_id: "dev_1" } as ScreenInfo,
  );
  expect(call).not.toHaveBeenCalled();
});
