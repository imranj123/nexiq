import { expect, it } from "@jest/globals";
import { NearbyProximity } from "../nearby-proximity";
import type { Found } from "../ble/radio";

const device: Found = { id: "player", service: "setup", rssi: -55, data: "" };

it("requires sustained close proximity and suppresses repeated setup presentations", () => {
  const policy = new NearbyProximity();
  expect(policy.observe(device, 1000)).toBe(false);
  expect(policy.observe(device, 1300)).toBe(false);
  expect(policy.observe(device, 1800)).toBe(true);
  policy.reset();
  expect(policy.observe(device, 2000)).toBe(false);
  expect(policy.observe(device, 301801)).toBe(false);
  expect(policy.observe(device, 302101)).toBe(false);
  expect(policy.observe(device, 302601)).toBe(true);
});

it("does not combine distant, stale, or claimed-device advertisements", () => {
  const policy = new NearbyProximity();
  policy.observe(device, 1000);
  policy.observe(device, 1300);
  expect(policy.observe({ ...device, rssi: -90 }, 1800)).toBe(false);
  expect(policy.observe(device, 2100)).toBe(false);
  expect(policy.observe(device, 10_000)).toBe(false);
  expect(policy.observe({ ...device, service: "owner" }, 10_500)).toBe(false);
  expect(policy.observe({ ...device, rssi: 127 }, 11_000)).toBe(false);
  expect(policy.observe(device, 11_500)).toBe(false);
});
