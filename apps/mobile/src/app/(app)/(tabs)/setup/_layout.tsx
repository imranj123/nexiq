import { Stack } from "expo-router";
import { stackScreenOptions, tabRootOptions } from "@/components/stack-options";

export default function SetupLayout() {
  return (
    <Stack screenOptions={stackScreenOptions()}>
      <Stack.Screen name="index" options={tabRootOptions("Setup")} />
      <Stack.Screen name="pair" options={{ title: "Pair a screen" }} />
    </Stack>
  );
}
