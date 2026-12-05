import { createContext, createElement as mockCreateElement, useContext, useState } from "react";
import { afterEach, expect, it, jest } from "@jest/globals";
import { Text, TextInput } from "react-native";
import { act, fireEvent, render } from "@testing-library/react-native";
import { PaletteRevisionContext } from "../palette-revision";
import { palette } from "../material";
import { NavigationTheme } from "../../components/ios/navigation-theme";
import { NavigationTheme as AndroidNavigationTheme } from "../../components/navigation-theme";
import { setBackgroundColorAsync } from "expo-system-ui";

const mockLightTheme = { dark: false, colors: { background: "#f2f2f2", card: "#ffffff", primary: "#007aff", text: "#000000", border: "#cccccc", notification: "#ff0000" }, fonts: {} };
const mockDarkTheme = { ...mockLightTheme, dark: true, colors: { ...mockLightTheme.colors, background: "#010101" } };
const mockThemeContext = createContext(mockLightTheme);
let mockScheme = "dark";
jest.mock("expo-system-ui", () => ({ setBackgroundColorAsync: jest.fn<() => Promise<void>>().mockResolvedValue(undefined) }));
jest.mock("../appearance", () => ({ resolvedScheme: () => mockScheme }));
jest.mock("expo-router", () => ({
  get DefaultTheme() { return mockLightTheme; },
  get DarkTheme() { return mockDarkTheme; },
  ThemeProvider: ({ value, children }: { value: typeof mockLightTheme; children: React.ReactNode }) => mockCreateElement(mockThemeContext.Provider, { value }, children),
}));

function Screen() {
  const theme = useContext(mockThemeContext);
  const [draft, setDraft] = useState("");
  return <><Text testID="navigator-ground">{theme.colors.background}</Text><Text testID="navigator-mode">{String(theme.dark)}</Text><TextInput accessibilityLabel="Draft" value={draft} onChangeText={setDraft} /></>;
}

const original = { ...palette };
afterEach(() => { Object.assign(palette, original); mockScheme = "dark"; jest.clearAllMocks(); });

it("matches iOS transition containers to live appearance without remounting screens", async () => {
  Object.assign(palette, { background: "#1c1c1e" });
  const page = <NavigationTheme><Screen /></NavigationTheme>;
  const view = await render(<PaletteRevisionContext.Provider value={0}>{page}</PaletteRevisionContext.Provider>);
  expect(view.getByTestId("navigator-ground").props.children).toBe("#1c1c1e");
  expect(view.getByTestId("navigator-mode").props.children).toBe("true");
  expect(setBackgroundColorAsync).toHaveBeenLastCalledWith("#1c1c1e");
  await fireEvent.changeText(view.getByLabelText("Draft"), "Keep this");
  Object.assign(palette, { background: "#f2f2f7" });
  mockScheme = "light";
  await act(() => view.rerender(<PaletteRevisionContext.Provider value={1}>{page}</PaletteRevisionContext.Provider>));
  expect(view.getByTestId("navigator-ground").props.children).toBe("#f2f2f7");
  expect(view.getByTestId("navigator-mode").props.children).toBe("false");
  expect(setBackgroundColorAsync).toHaveBeenLastCalledWith("#f2f2f7");
  expect(view.getByLabelText("Draft").props.value).toBe("Keep this");
});

it("leaves Android's existing navigator theme alone", async () => {
  const view = await render(<AndroidNavigationTheme><Screen /></AndroidNavigationTheme>);
  expect(view.getByTestId("navigator-ground").props.children).toBe(mockLightTheme.colors.background);
  expect(setBackgroundColorAsync).not.toHaveBeenCalled();
});
