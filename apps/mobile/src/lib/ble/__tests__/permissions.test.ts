import { expect, it, jest } from "@jest/globals";
import { hasBluetoothPermission } from "../permissions";
import { radio } from "../../../../modules/nexiq-ble";

jest.mock("../../../../modules/nexiq-ble", () => ({
  radio: { bluetoothAuthorized: jest.fn(() => false), state: jest.fn() },
}));
it("does not initialize Bluetooth or prompt during automatic discovery without existing consent", async () => {
  expect(await hasBluetoothPermission()).toBe(false);
  expect(radio.state).not.toHaveBeenCalled();
  jest.mocked(radio.bluetoothAuthorized).mockReturnValue(true);
  expect(await hasBluetoothPermission()).toBe(true);
  expect(radio.state).not.toHaveBeenCalled();
});
