import { memo, useState } from "react";
import { afterEach, expect, it, jest } from "@jest/globals";
import { TextInput } from "react-native";
import { fireEvent, render } from "@testing-library/react-native";
import { palette } from "../material";
import { PaletteRevisionContext } from "../palette-revision";
import { Card, CardCaption } from "@/components/m3/cards.android";

jest.mock("@expo/ui/jetpack-compose", () => {
  const { View, Text } = require("react-native");
  return { Column: View, Row: View, Box: View, Text, Icon: View };
});
jest.mock("@expo/ui/jetpack-compose/modifiers", () => ({
  background: (color: string) => ({ background: color }),
  fillMaxWidth: () => ({}),
  paddingAll: () => ({}),
  clip: () => ({}),
  Shapes: { RoundedCorner: () => ({}) },
}));

const oldPalette = { ...palette };
afterEach(() => { Object.assign(palette, oldPalette); });
const MemoCard = memo(Card);
const MemoCaption = memo(CardCaption);
function Draft() {
  const [value, setValue] = useState("");
  return (
    <TextInput
      accessibilityLabel="Draft"
      value={value}
      onChangeText={setValue}
    />
  );
}

it("refreshes memoized card surface and text together without losing child state", async () => {
  const card = <MemoCard tone="hero"><MemoCaption tone="hero">Screens online</MemoCaption><Draft /></MemoCard>;
  const view = await render(
    <PaletteRevisionContext.Provider value={0}>
      {card}
    </PaletteRevisionContext.Provider>,
  );
  await fireEvent.changeText(view.getByLabelText("Draft"), "Keep this");
  Object.assign(palette, {
    primaryContainer: "#d4efcf",
    onPrimaryContainer: "#123410",
  });
  await view.rerender(
    <PaletteRevisionContext.Provider value={1}>
      {card}
    </PaletteRevisionContext.Provider>,
  );
  const caption = view.getByText("Screens online");
  expect(caption.props.color).toBe("#123410");
  expect(caption.parent?.props.modifiers).toContainEqual({
    background: "#d4efcf",
  });
  expect(view.getByLabelText("Draft").props.value).toBe("Keep this");
});
