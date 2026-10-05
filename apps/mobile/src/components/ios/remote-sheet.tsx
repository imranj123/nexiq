import { StyleSheet } from "react-native";
import { BottomSheet, Button, Host, HStack, Image, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import {
  accessibilityLabel,
  buttonStyle,
  controlSize,
  font,
  foregroundStyle,
  frame,
  multilineTextAlignment,
  padding,
  presentationDetents,
  presentationDragIndicator,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import type { RemoteAction } from "@/lib/api";
import { viaLabel, type LinkVia } from "@/lib/use-screen-link";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
import { FILL } from "./shared";

const PAD = 72;

/**
 * The phone remote on iOS, as a system sheet: a round pad in glass, and the
 * other keys as glass buttons. Arrows, OK, Home and Settings are the keys a
 * keyboard sends to the display; Identify only flashes the name. Under the
 * title, how presses travel: over Bluetooth when the screen is close.
 */
export function RemoteSheet({
  visible,
  note,
  via,
  onPress,
  onDismiss,
}: {
  visible: boolean;
  note: string;
  via: LinkVia;
  onPress: (action: RemoteAction) => void;
  onDismiss: () => void;
}) {
  return (
    <Host colorScheme={resolvedScheme()} style={styles.detached}>
      <BottomSheet
        isPresented={visible}
        onIsPresentedChange={(presented) => {
          if (!presented) onDismiss();
        }}
      >
        <VStack
          spacing={14}
          modifiers={[
            padding({ horizontal: 20, top: 24, bottom: 20 }),
            presentationDetents(["large"]),
            presentationDragIndicator("visible"),
            tint(palette.primary),
          ]}
        >
          <Text modifiers={[font({ textStyle: "title2", weight: "bold" })]}>Remote</Text>
          <HStack spacing={6}>
            <Image
              systemName={via === "nearby" ? "dot.radiowaves.left.and.right" : "globe"}
              modifiers={[font({ textStyle: "footnote" }), foregroundStyle(via === "nearby" ? palette.primary : { type: "hierarchical", style: "secondary" })]}
            />
            <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
              {viaLabel(via)}
            </Text>
          </HStack>
          <Text
            modifiers={[
              font({ textStyle: "subheadline" }),
              multilineTextAlignment("center"),
              foregroundStyle({ type: "hierarchical", style: "secondary" }),
            ]}
          >
            Arrows move. OK selects. Home leaves settings.
          </Text>
          {note ? (
            <Text modifiers={[font({ textStyle: "footnote" }), multilineTextAlignment("center"), foregroundStyle(palette.error)]}>
              {note}
            </Text>
          ) : null}
          <VStack spacing={12}>
            <PadKey symbol="chevron.up" label="Up" onPress={() => onPress("up")} />
            <HStack spacing={12}>
              <PadKey symbol="chevron.left" label="Left" onPress={() => onPress("left")} />
              <PadKey title="OK" label="OK" prominent onPress={() => onPress("ok")} />
              <PadKey symbol="chevron.right" label="Right" onPress={() => onPress("right")} />
            </HStack>
            <PadKey symbol="chevron.down" label="Down" onPress={() => onPress("down")} />
          </VStack>
          <HStack spacing={8}>
            <Wide label="Home" symbol="house" onPress={() => onPress("home")} />
            <Wide label="Settings" symbol="gearshape" onPress={() => onPress("settings")} />
          </HStack>
          <HStack spacing={8}>
            <Wide label="Back" symbol="arrow.uturn.backward" onPress={() => onPress("back")} />
            <Wide label="Identify" symbol="eye" onPress={() => onPress("identify")} />
          </HStack>
          <HStack spacing={8}>
            <Wide label="Sleep" symbol="moon" onPress={() => onPress("sleep")} />
            <Wide label="Wake" symbol="sun.max" onPress={() => onPress("wake")} />
          </HStack>
          <Wide label="Refresh" symbol="arrow.clockwise" onPress={() => onPress("refresh")} />
          <Spacer />
        </VStack>
      </BottomSheet>
    </Host>
  );
}

/** One key of the round pad: a glyph, or OK in the accent. */
function PadKey({
  symbol,
  title,
  label,
  prominent,
  onPress,
}: {
  symbol?: SFSymbol;
  title?: string;
  label: string;
  prominent?: boolean;
  onPress: () => void;
}) {
  return (
    <Button
      onPress={onPress}
      modifiers={[buttonStyle(prominent ? "glassProminent" : "glass"), controlSize("extraLarge"), accessibilityLabel(label)]}
    >
      {symbol ? (
        <Image systemName={symbol} modifiers={[font({ size: 24, weight: "semibold" }), frame({ width: PAD - 32, height: PAD - 32 })]} />
      ) : (
        <Text modifiers={[font({ textStyle: "title3", weight: "bold" }), frame({ width: PAD - 32, height: PAD - 32 })]}>{title}</Text>
      )}
    </Button>
  );
}

function Wide({ label, symbol, onPress }: { label: string; symbol: SFSymbol; onPress: () => void }) {
  return (
    <Button
      label={label}
      systemImage={symbol}
      onPress={onPress}
      modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL })]}
    />
  );
}

const styles = StyleSheet.create({
  detached: { position: "absolute", width: 0, height: 0 },
});
