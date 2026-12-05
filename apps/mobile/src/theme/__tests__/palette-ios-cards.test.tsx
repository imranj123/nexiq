import { memo, useState } from "react";
import { afterEach, expect, it, jest } from "@jest/globals";
import { AppState, type AppStateStatus, TextInput } from "react-native";
import { act, fireEvent, render } from "@testing-library/react-native";
import { palette } from "../material";
import { PaletteRevisionContext } from "../palette-revision";
import { Card, CardCaption, CardPage, ColorWash } from "../../components/ios/surfaces";

let mockScheme = "dark";
let mockFocused = true;
let mockReducedTransparency = true;
jest.mock("../appearance", () => ({ resolvedScheme: () => mockScheme }));
jest.mock("@/lib/use-accessibility-preferences", () => ({ useAccessibilityPreferences: () => ({ reducedMotion: false, reducedTransparency: mockReducedTransparency }) }));
jest.mock("../../../modules/nexiq-scroll-edge", () => ({ ScrollEdgeLink: () => null }));
jest.mock("expo-router", () => ({ Stack: { Screen: () => null }, useFocusEffect: (callback: () => (() => void)) => require("react").useEffect(() => mockFocused ? callback() : undefined, [callback, mockFocused]) }));
jest.mock("react-native-safe-area-context", () => ({ useSafeAreaInsets: () => ({ bottom: 34 }) }));
jest.mock("react-native-reanimated", () => ({ __esModule: true, default: { View: require("react-native").View }, FadeInUp: {}, FadeOutDown: {} }));
jest.mock("@expo/ui/swift-ui", () => {
  const { View, Text } = require("react-native");
  return { Background: View, Button: View, Circle: View, RoundedRectangle: View, HStack: View, Host: (props: object) => require("react").createElement(View, { ...props, testID: "native-host" }), Image: View, ScrollView: View, Spacer: View, Text, VStack: View, ZStack: View };
});
jest.mock("@expo/ui/swift-ui/modifiers", () => ({
  background: (color: string) => ({ background: color }),
  foregroundStyle: (color: string) => ({ foreground: color }),
  listRowBackground: () => ({}), listRowInsets: () => ({}), listRowSeparator: () => ({}),
  frame: () => ({}), padding: () => ({}), font: () => ({}), tint: () => ({}), contentTransition: () => ({}), animation: () => ({}),
  blur: () => ({}), offset: () => ({}),
  Animation: { spring: () => ({}), easeInOut: () => ({}) }, shapes: { roundedRectangle: () => ({}), capsule: () => ({}), rectangle: () => ({}) },
}));
const before = { ...palette };
afterEach(() => { Object.assign(palette, before); mockScheme = "dark"; mockFocused = true; mockReducedTransparency = true; jest.useRealTimers(); jest.restoreAllMocks(); });
const MemoCard = memo(Card), MemoCaption = memo(CardCaption), MemoPage = memo(CardPage);
function Draft() {
  const [value, setValue] = useState("");
  return <TextInput accessibilityLabel="Draft" value={value} onChangeText={setValue} />;
}
it("changes mounted SwiftUI hosts, card surfaces and captions together while retaining drafts", async () => {
  const page = <MemoPage title="Preview"><MemoCard><MemoCaption>Screens online</MemoCaption><Draft /></MemoCard></MemoPage>;
  const view = await render(<PaletteRevisionContext.Provider value={0}>{page}</PaletteRevisionContext.Provider>);
  await fireEvent.changeText(view.getByLabelText("Draft"), "Keep this");
  Object.assign(palette, { surfaceContainer: "#ffffff", onSurface: "#000000", onSurfaceVariant: "#636366", background: "#f2f2f7" });
  mockScheme = "light";
  await view.rerender(<PaletteRevisionContext.Provider value={1}>{page}</PaletteRevisionContext.Provider>);
  const caption = view.getByText("Screens online");
  expect(caption.props.modifiers).toContainEqual({ foreground: "#636366" });
  expect(caption.parent?.props.modifiers).toContainEqual({ background: "#ffffff" });
  for (const host of view.getAllByTestId("native-host")) expect(host.props.colorScheme).toBe("light");
  expect(view.getByLabelText("Draft").props.value).toBe("Keep this");
});


it("runs the color wash only while focused and foregrounded", async () => {
  jest.useFakeTimers();
  mockReducedTransparency = false;
  const intervals = jest.spyOn(global, "setInterval");
  const clear = jest.spyOn(global, "clearInterval");
  const initialState = AppState.currentState;
  AppState.currentState = "active";
  let change!: (state: AppStateStatus) => void;
  const remove = jest.fn();
  jest.spyOn(AppState, "addEventListener").mockImplementation((_event, listener) => {
    change = listener;
    return { remove };
  });
  try {
    const view = await render(<ColorWash />);
    expect(intervals).toHaveBeenCalledTimes(1);
    expect(intervals).toHaveBeenLastCalledWith(expect.any(Function), 20000);
    await act(() => change("background"));
    expect(clear).toHaveBeenCalledWith(intervals.mock.results[0].value);
    await act(() => change("active"));
    expect(intervals).toHaveBeenCalledTimes(2);
    mockFocused = false;
    await view.rerender(<ColorWash />);
    expect(clear).toHaveBeenCalledWith(intervals.mock.results[1].value);
    mockFocused = true;
    await view.rerender(<ColorWash />);
    expect(intervals).toHaveBeenCalledTimes(3);
    await view.unmount();
    expect(clear).toHaveBeenCalledWith(intervals.mock.results[2].value);
    expect(remove).toHaveBeenCalled();
  } finally {
    AppState.currentState = initialState;
  }
});
