import { beforeEach, expect, it, jest } from "@jest/globals";
import { scanForScreens } from "../radio";
import { radio } from "../../../../modules/nexiq-ble";

jest.mock("../../../../modules/nexiq-ble", () => ({
  hasRadio: true,
  radio: {
    on: jest.fn(() => ({ remove: jest.fn() })),
    startScan: jest.fn(),
    stopScan: jest.fn(),
  },
}));
beforeEach(() => {
  jest.clearAllMocks();
});

it("keeps setup scanning when a landing page releases its scan", () => {
  const landing = scanForScreens(() => {});
  const setup = scanForScreens(() => {});
  expect(radio.startScan).toHaveBeenCalledTimes(1);
  landing();
  landing();
  expect(radio.stopScan).not.toHaveBeenCalled();
  setup();
  expect(radio.stopScan).toHaveBeenCalledTimes(1);
});

it("releases failed startup so a later scan can restart", () => {
  jest.mocked(radio.startScan).mockImplementationOnce(() => {
    throw new Error("Bluetooth off");
  });
  expect(() => scanForScreens(() => {})).toThrow("Bluetooth off");
  const stop = scanForScreens(() => {});
  expect(radio.startScan).toHaveBeenCalledTimes(2);
  stop();
});
