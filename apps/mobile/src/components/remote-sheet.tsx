import { Modal, Pressable, Text, View } from "react-native";
import type { RemoteAction } from "@/lib/api";
import { viaLabel, type LinkVia } from "@/lib/use-screen-link";
import { typeScale } from "@/constants/m3";
import { palette } from "@/theme/material";

/**
 * The phone remote, as a bottom sheet: the web's fallback (iOS draws its own,
 * `ios/remote-sheet.tsx`; Android's is in its device view). Arrows, OK, Home
 * and Settings are the keys a keyboard sends to the display. Identify only
 * flashes the name.
 */
export function RemoteSheet({
  visible,
  output,
  note,
  via,
  onPress,
  onDismiss,
}: {
  visible: boolean;
  output?: string;
  note: string;
  via: LinkVia;
  onPress: (action: RemoteAction) => void;
  onDismiss: () => void;
}) {
  return (
    <Modal
      visible={visible}
      animationType="slide"
      transparent
      onRequestClose={onDismiss}
    >
      <Pressable
        style={{ flex: 1, backgroundColor: "#00000080" }}
        onPress={onDismiss}
      />
      <View
        style={{
          backgroundColor: palette.surfaceContainerLow,
          borderTopLeftRadius: 28,
          borderTopRightRadius: 28,
          paddingHorizontal: 20,
          paddingTop: 12,
          paddingBottom: 28,
          gap: 14,
          alignItems: "center",
        }}
      >
        <View style={{ width: 36, height: 4, borderRadius: 2, backgroundColor: palette.outlineVariant }} />
        <Text style={[typeScale.titleLarge, { color: palette.onSurface }]}>{output ? `Remote · ${output}` : "Remote"}</Text>
        <Text style={[typeScale.labelMedium, { color: palette.onSurfaceVariant }]}>{viaLabel(via)}</Text>
        <Text style={[typeScale.bodyMedium, { color: palette.onSurfaceVariant, textAlign: "center" }]}>
          {output ? "Use arrows to move and OK to select." : "Arrows move. OK selects. Home opens or closes the on-screen controls."}
        </Text>
        {note ? (
          <Text style={[typeScale.bodyMedium, { color: palette.primary, textAlign: "center" }]}>{note}</Text>
        ) : null}
        <View style={{ alignItems: "center", gap: 12 }}>
          <View style={{ flexDirection: "row", gap: 12 }}>
            <PadGap />
            <PadKey label="↑" onPress={() => onPress("up")} />
            <PadGap />
          </View>
          <View style={{ flexDirection: "row", gap: 12 }}>
            <PadKey label="←" onPress={() => onPress("left")} />
            <PadKey label="OK" filled onPress={() => onPress("ok")} />
            <PadKey label="→" onPress={() => onPress("right")} />
          </View>
          <View style={{ flexDirection: "row", gap: 12 }}>
            <PadGap />
            <PadKey label="↓" onPress={() => onPress("down")} />
            <PadGap />
          </View>
        </View>
        {!output && <View style={{ flexDirection: "row", gap: 8, alignSelf: "stretch" }}>
          <Wide label="Home" onPress={() => onPress("home")} />
          <Wide label="Settings" onPress={() => onPress("settings")} />
        </View>}
        <View style={{ flexDirection: "row", gap: 8, alignSelf: "stretch" }}>
          <Wide label="Back" onPress={() => onPress("back")} />
          <Wide label="Identify" onPress={() => onPress("identify")} />
        </View>
        {!output && <>
          <View style={{ flexDirection: "row", gap: 8, alignSelf: "stretch" }}>
            <Wide label="Sleep" onPress={() => onPress("sleep")} />
            <Wide label="Wake" onPress={() => onPress("wake")} />
          </View>
          <Wide label="Refresh" onPress={() => onPress("refresh")} />
        </>}
      </View>
    </Modal>
  );
}

function PadGap() {
  return <View style={{ width: 72, height: 72 }} />;
}

function PadKey({
  label,
  filled,
  onPress,
}: {
  label: string;
  filled?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={
        (
          { "↑": "Up", "↓": "Down", "←": "Left", "→": "Right" } as Record<
            string,
            string
          >
        )[label] ?? label
      }
      onPress={onPress}
      style={{
        width: 72,
        height: 72,
        borderRadius: 36,
        alignItems: "center",
        justifyContent: "center",
        backgroundColor: filled
          ? palette.primary
          : palette.surfaceContainerHighest,
      }}
    >
      <Text
        style={[
          typeScale.titleMedium,
          { color: filled ? palette.onPrimary : palette.onSurface },
        ]}
      >
        {label}
      </Text>
    </Pressable>
  );
}

function Wide({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={
        (
          { "↑": "Up", "↓": "Down", "←": "Left", "→": "Right" } as Record<
            string,
            string
          >
        )[label] ?? label
      }
      onPress={onPress}
      style={{
        flex: 1,
        height: 48,
        borderRadius: 24,
        alignItems: "center",
        justifyContent: "center",
        borderWidth: 1,
        borderColor: palette.outline,
      }}
    >
      <Text style={[typeScale.labelLarge, { color: palette.primary }]}>
        {label}
      </Text>
    </Pressable>
  );
}
