import { StyleSheet } from "react-native";
import { withHaptic } from "@/lib/haptics";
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
import type { ComponentProps } from "react";
import type { SFSymbol } from "sf-symbols-typescript";
import type { RemoteAction } from "@/lib/api";
import { viaLabel } from "@/lib/use-screen-link";
import { usePalette } from "@/theme/use-palette";
import type { RemoteSheet as SharedRemoteSheet } from "../remote-sheet";
import { FILL } from "./shared";

const PAD = 72;

/**
 * The phone remote on iOS, as a system sheet: a round pad in glass, and the
 * other keys as glass buttons. Arrows, OK, Home and Settings are the keys a
 * keyboard sends to the display; Identify only flashes the name. Under the
 * title, how presses travel: over Bluetooth when the screen is close. With
 * `output`, it drives one HDMI output: its arrows, OK, Back and Identify.
 */
export function RemoteSheet({
  visible,
  output,
  note,
  via,
  onPress,
  onDismiss,
}: ComponentProps<typeof SharedRemoteSheet>) {
  const palette = usePalette();
  const press = (action: RemoteAction) => withHaptic(() => onPress(action));
  return (
    <Host colorScheme={palette.scheme} style={styles.detached}>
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
          <Text modifiers={[font({ textStyle: "title2", weight: "bold" })]}>{output ? `Remote · ${output}` : "Remote"}</Text>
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
            {output ? "Arrows move. OK selects." : "Arrows move. OK selects. Home opens or closes the on-screen controls."}
          </Text>
          {note ? (
            <Text modifiers={[font({ textStyle: "footnote" }), multilineTextAlignment("center"), foregroundStyle(palette.primary)]}>
              {note}
            </Text>
          ) : null}
          <VStack spacing={12}>
            <PadKey symbol="chevron.up" label="Up" onPress={press("up")} />
            <HStack spacing={12}>
              <PadKey symbol="chevron.left" label="Left" onPress={press("left")} />
              <PadKey title="OK" label="OK" prominent onPress={press("ok")} />
              <PadKey symbol="chevron.right" label="Right" onPress={press("right")} />
            </HStack>
            <PadKey symbol="chevron.down" label="Down" onPress={press("down")} />
          </VStack>
          {output ? null : (
            <HStack spacing={8}>
              <Wide label="Home" symbol="house" onPress={press("home")} />
              <Wide label="Settings" symbol="gearshape" onPress={press("settings")} />
            </HStack>
          )}
          <HStack spacing={8}>
            <Wide label="Back" symbol="arrow.uturn.backward" onPress={press("back")} />
            <Wide label="Identify" symbol="eye" onPress={press("identify")} />
          </HStack>
          {output ? null : (
            <>
              <HStack spacing={8}>
                <Wide label="Sleep" symbol="moon" onPress={press("sleep")} />
                <Wide label="Wake" symbol="sun.max" onPress={press("wake")} />
              </HStack>
              <Wide label="Refresh" symbol="arrow.clockwise" onPress={press("refresh")} />
            </>
          )}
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
