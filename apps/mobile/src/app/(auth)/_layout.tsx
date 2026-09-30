import { Stack } from "expo-router";
import { palette } from "@/theme/material";

export default function AuthLayout() {
  return (
    <Stack
      screenOptions={{
        headerStyle: { backgroundColor: palette.background },
        headerTintColor: palette.onSurface,
        headerShadowVisible: false,
        contentStyle: { backgroundColor: palette.background },
      }}
    >
      <Stack.Screen name="login" options={{ headerShown: false }} />
      <Stack.Screen name="second-factor" options={{ headerShown: false }} />
      <Stack.Screen name="organization" options={{ headerShown: false }} />
    </Stack>
  );
}
