import { beforeEach, expect, it, jest } from "@jest/globals";
import { render, waitFor } from "@testing-library/react-native";
import ManageScreen from "../../app/(app)/manage-screen";
import { rememberManagementLink, takeManagementLink } from "../management-link";

let mockStage = "signed-out";
let mockParams = { device: "dev_1", nonce: "A".repeat(43) };
const mockGetDevice = jest.fn<() => Promise<{ id: string; name: string }>>();
jest.mock("expo-router", () => ({
  useLocalSearchParams: () => mockParams,
  useRouter: () => ({ back: jest.fn() }),
}));
jest.mock("@/lib/auth", () => ({
  useAuth: () => ({ stage: mockStage, me: { role: "owner" } }),
}));
jest.mock("@/theme/palette-revision", () => ({ usePaletteRevision: () => 0 }));
jest.mock("@/lib/api", () => ({
  getDevice: (..._args: unknown[]) => mockGetDevice(),
  approveDeviceManagement: jest.fn(),
  managementApprovalStatus: jest.fn(),
}));
jest.mock("@/components/m3", () => {
  const React = require("react");
  const View = require("react-native").View;
  return {
    M3Screen: ({ children }: { children: unknown }) =>
      React.createElement(View, null, children),
    M3Row: () => null,
    M3Section: () => null,
    M3Button: () => null,
    M3Dialog: () => null,
  };
});

beforeEach(() => {
  takeManagementLink();
  mockStage = "signed-out";
  mockParams = { device: "dev_1", nonce: "A".repeat(43) };
  mockGetDevice.mockReset().mockResolvedValue({ id: "dev_1", name: "Lobby" });
});

it("preserves a scan while the signed-out route mounts before login redirects", async () => {
  rememberManagementLink(mockParams);
  const view = await render(<ManageScreen />);
  expect(mockGetDevice).not.toHaveBeenCalled();
  const restored = takeManagementLink();
  expect(restored).toEqual(mockParams);
  // AuthGate uses this restored route after login; the authenticated page can load it.
  mockStage = "signed-in";
  await view.rerender(<ManageScreen />);
  await waitFor(() => expect(mockGetDevice).toHaveBeenCalledTimes(1));
});

it("loads the replacement device when another code updates a warm route", async () => {
  mockStage = "signed-in";
  const view = await render(<ManageScreen />);
  await waitFor(() => expect(mockGetDevice).toHaveBeenCalledTimes(1));
  mockParams = { device: "dev_2", nonce: "E".repeat(42) + "A" };
  await view.rerender(<ManageScreen />);
  await waitFor(() => expect(mockGetDevice).toHaveBeenCalledTimes(2));
});
