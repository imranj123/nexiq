import { Stack } from "expo-router";
import { usePalette } from "@/theme/use-palette";

export default function AuthLayout() {
  const palette = usePalette();
  return (
    <Stack
      screenOptions={{
        headerStyle: { backgroundColor: palette.background },
        headerTintColor: palette.onSurface,
        headerShadowVisible: false,
        contentStyle: { backgroundColor: palette.background },
        animation: "default",
      }}
    >
      <Stack.Screen name="login" options={{ headerShown: false }} />
      <Stack.Screen name="second-factor" options={{ headerShown: false }} />
      <Stack.Screen name="organization" options={{ headerShown: false }} />
    </Stack>
  );
}
