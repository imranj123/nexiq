import { usePalette } from "@/theme/use-palette";
import { Stack } from "expo-router";
import { stackScreenOptions, tabRootOptions } from "@/components/stack-options";

export default function SetupLayout() {
  const palette = usePalette();
  return (
    <Stack screenOptions={stackScreenOptions(palette)}>
      <Stack.Screen name="index" options={tabRootOptions("Setup")} />
      <Stack.Screen name="pair" options={{ title: "Pair a screen" }} />
    </Stack>
  );
}
