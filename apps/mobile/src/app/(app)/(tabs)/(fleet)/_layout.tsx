import { usePalette } from "@/theme/use-palette";
import { Stack } from "expo-router";
import { stackScreenOptions, tabRootOptions } from "@/components/stack-options";

/**
 * A stack of its own so the tab has a navigation bar on iOS, where native tabs
 * carry none. On Android the header is off and the screen draws its own.
 */
export default function FleetLayout() {
  const palette = usePalette();
  return (
    <Stack screenOptions={stackScreenOptions(palette)}>
      <Stack.Screen name="index" options={tabRootOptions("Fleet")} />
    </Stack>
  );
}
