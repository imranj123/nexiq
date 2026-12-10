import { createElement, memo, useState } from "react";
import { expect, it } from "@jest/globals";
import { Text, TextInput } from "react-native";
import { fireEvent, render } from "@testing-library/react-native";
import { PaletteRevisionContext, usePaletteRevision } from "../palette-revision";

const DraftRoute = memo(function DraftRoute() {
  const revision = usePaletteRevision();
  const [draft, setDraft] = useState("");
  return <>
    <Text>Theme {revision}</Text>
    <TextInput accessibilityLabel="Display name" value={draft} onChangeText={setDraft} />
  </>;
});

it("updates an already mounted route without discarding its draft", async () => {
  const route = createElement(DraftRoute);
  const view = await render(<PaletteRevisionContext.Provider value={0}>{route}</PaletteRevisionContext.Provider>);
  await fireEvent.changeText(view.getByLabelText("Display name"), "Lobby draft");
  await view.rerender(<PaletteRevisionContext.Provider value={1}>{route}</PaletteRevisionContext.Provider>);
  expect(view.getByText("Theme 1")).toBeTruthy();
  expect(view.getByLabelText("Display name").props.value).toBe("Lobby draft");
});
