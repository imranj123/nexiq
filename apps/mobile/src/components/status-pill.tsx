import { StyleSheet, Text, View } from "react-native";
import { palette } from "@/theme/material";

/**
 * Small state badge. Material 3 shape and label-small typography, drawn in
 * React Native because a Compose host per list row costs more than it returns.
 */
export function StatusPill({ online }: { online: boolean }) {
  return (
    <View
      style={[
        styles.pill,
        online
          ? styles.pillOnline
          : { backgroundColor: palette.surfaceContainerHighest },
      ]}
    >
      <Text
        style={[
          styles.pillText,
          online ? styles.pillTextOnline : { color: palette.onSurfaceVariant },
        ]}
      >
        {online ? "Online" : "Offline"}
      </Text>
    </View>
  );
}

// Only fixed colours live in the sheet. The palette-derived ones are applied
// inline so they are read at render time — `StyleSheet.create` runs once, and a
// wallpaper change would never reach it.
const styles = StyleSheet.create({
  pill: {
    borderRadius: 8,
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  pillOnline: {
    backgroundColor: "#123021",
  },
  pillText: {
    fontSize: 11,
    fontWeight: "500",
    letterSpacing: 0.5,
  },
  pillTextOnline: {
    color: "#7ee2a8",
  },
});
