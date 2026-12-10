import { memo } from "react";
import { afterEach, expect, it, jest } from "@jest/globals";
import { render } from "@testing-library/react-native";
import { palette } from "../material";
import { PaletteRevisionContext } from "../palette-revision";
import { ScrollEdgeLink } from "../../../modules/nexiq-scroll-edge";

jest.mock("../appearance", () => ({ resolvedScheme: () => "dark" }));
jest.mock("expo", () => ({ requireNativeView: () => require("react-native").View }));
const original = { ...palette };
afterEach(() => { Object.assign(palette, original); });
const MemoLink = memo(ScrollEdgeLink);

it("updates the mounted native subtitle color when appearance changes", async () => {
  palette.onSurfaceVariant = "#636366";
  const link = <MemoLink subtitle="1 item · 2 folders" />;
  const view = await render(<PaletteRevisionContext.Provider value={0}>{link}</PaletteRevisionContext.Provider>);
  expect(view.toJSON()?.props.subtitleColor).toBe("#636366");
  palette.onSurfaceVariant = "#aeaeb2";
  await view.rerender(<PaletteRevisionContext.Provider value={1}>{link}</PaletteRevisionContext.Provider>);
  expect(view.toJSON()?.props.subtitleColor).toBe("#aeaeb2");
});
