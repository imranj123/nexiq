import { useEffect, useMemo, type ReactNode } from "react";
import { DarkTheme, DefaultTheme, ThemeProvider } from "expo-router";
import { setBackgroundColorAsync } from "expo-system-ui";
import { usePalette } from "@/theme/use-palette";

/** Native transition containers must share the screen's appearance. */
export function NavigationTheme({ children }: { children: ReactNode }) {
  const palette = usePalette();
  useEffect(() => {
    // UIKit exposes the window around its rounded push/pop snapshots.
    void setBackgroundColorAsync(palette.background);
  }, [palette.background]);
  const base = palette.scheme === "dark" ? DarkTheme : DefaultTheme;
  const theme = useMemo(() => ({
    ...base,
    colors: {
      ...base.colors,
      background: palette.background,
      card: palette.background,
      primary: palette.primary,
      text: palette.onSurface,
      border: palette.outlineVariant,
      notification: palette.error,
    },
  }), [base, palette]);
  return <ThemeProvider value={theme}>{children}</ThemeProvider>;
}
