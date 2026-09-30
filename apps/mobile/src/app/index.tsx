import { Redirect } from "expo-router";
import { View } from "react-native";
import { Loading } from "@/components/ui";
import { useAuth } from "@/lib/auth";
import { palette } from "@/theme/material";

export default function Index() {
  const { ready, stage } = useAuth();

  if (!ready) {
    return (
      <View
        style={{
          flex: 1,
          backgroundColor: palette.background,
          alignItems: "center",
          justifyContent: "center",
        }}
      >
        <Loading size={24} />
      </View>
    );
  }

  if (stage === "signed-in") {
    return <Redirect href="/(app)/(tabs)/(fleet)" />;
  }
  if (stage === "choose-org") {
    return <Redirect href="/(auth)/organization" />;
  }

  return <Redirect href="/(auth)/login" />;
}
