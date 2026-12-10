import { afterEach, describe, expect, it, jest } from "@jest/globals";
import {
  parseManagementLink,
  rememberManagementLink,
  takeManagementLink,
} from "../management-link";

afterEach(() => {
  takeManagementLink();
  jest.useRealTimers();
});
describe("management challenge handoff", () => {
  const link = { device: "dev_1", nonce: "A".repeat(43) };
  it("rejects ambiguous and malformed scan parameters", () => {
    expect(parseManagementLink(link)).toEqual(link);
    expect(
      parseManagementLink({ ...link, device: ["dev_1", "dev_2"] }),
    ).toBeNull();
    expect(parseManagementLink({ ...link, device: "../other" })).toBeNull();
    expect(parseManagementLink({ ...link, nonce: "a".repeat(43) })).toBeNull();
  });
  it("restores a challenge once after login and expires it in memory", () => {
    jest.useFakeTimers();
    rememberManagementLink(link);
    expect(takeManagementLink()).toEqual(link);
    expect(takeManagementLink()).toBeNull();
    rememberManagementLink(link);
    jest.advanceTimersByTime(120_000);
    expect(takeManagementLink()).toBeNull();
  });
});
