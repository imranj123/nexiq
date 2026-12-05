import { act, renderHook } from "@testing-library/react-native";
import { expect, it, jest } from "@jest/globals";
import { setAppearanceChoice, useAppearanceChoice } from "../appearance";
import { useSystemPalette } from "../use-system-palette";

jest.mock("../material", () => ({ refreshPalette: jest.fn(() => false) }));

it("publishes manual appearance changes to mounted consumers even with unchanged roles", async () => {
  const view = await renderHook(() => ({
    choice: useAppearanceChoice(),
    revision: useSystemPalette(),
  }));
  const before = view.result.current.revision;
  await act(async () => {
    await setAppearanceChoice("light");
  });
  expect(view.result.current).toEqual({
    choice: "light",
    revision: before + 1,
  });
  await act(async () => {
    await setAppearanceChoice("dark");
  });
  expect(view.result.current).toEqual({ choice: "dark", revision: before + 2 });
  await act(async () => {
    await setAppearanceChoice("dark");
  });
  expect(view.result.current.revision).toBe(before + 2);
  await act(async () => {
    await setAppearanceChoice("system");
  });
});
