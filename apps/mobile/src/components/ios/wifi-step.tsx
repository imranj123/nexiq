import { useState } from "react";
import {
  Button,
  Divider,
  HStack,
  Image,
  Menu,
  ProgressView,
  SecureField,
  Spacer,
  Text,
  VStack,
} from "@expo/ui/swift-ui";
import {
  accessibilityLabel,
  buttonStyle,
  contentShape,
  controlSize,
  disabled as disabledModifier,
  font,
  foregroundStyle,
  frame,
  glassEffect,
  lineLimit,
  multilineTextAlignment,
  padding,
  shapes,
  submitLabel,
  textContentType,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import type { WifiNetwork } from "@/lib/api";
import { palette } from "@/theme/material";
import { ButtonSpinner, FILL } from "./shared";

// The Wi-Fi step and the pieces iOS's setup cards share: adding a screen
// (add-screen-view.tsx) and changing a screen's Wi-Fi (wifi-change-view.tsx).

/** Networks listed before the rest go into "All Networks". */
const SHOWN = 4;

/** What the Wi-Fi step needs from a flow. */
export interface WifiPicker {
  screenName: string;
  networks: WifiNetwork[];
  scanning: boolean;
  busy: boolean;
  error: string;
  scan: () => Promise<void>;
  join: (ssid: string, password?: string) => Promise<void>;
}

export function WifiStep({
  flow,
  selected,
  onSelect,
  onSkipToPair,
}: {
  flow: WifiPicker;
  selected: WifiNetwork | null;
  onSelect: (network: WifiNetwork | null) => void;
  /** Setup only: "Already Online? Pair with Code". */
  onSkipToPair?: () => void;
}) {
  const [password, setPassword] = useState("");
  // Once a network is picked it stands alone, with its password, until the
  // person goes back to the list (the corner's back button, or the row again).
  const shown = selected ? [selected] : flow.networks.slice(0, SHOWN);
  const rest = selected ? [] : flow.networks.slice(SHOWN);
  const choose = (network: WifiNetwork | null) => {
    onSelect(network);
    setPassword("");
  };
  const secured = selected ? !/open|none/i.test(selected.security) : false;

  if (flow.scanning) {
    return (
      <>
        <Heading
          symbol="wifi"
          title="Looking for the Player"
          body="Reading nearby networks from the player…"
        />
        <ProgressView />
      </>
    );
  }

  return (
    <>
      <Heading
        symbol="wifi"
        title="Choose a Network"
        body={`${flow.screenName} will join it and stay connected.`}
      />

      <VStack
        spacing={0}
        modifiers={[
          glassEffect({
            glass: { variant: "regular" },
            shape: "roundedRectangle",
            cornerRadius: 22,
          }),
        ]}
      >
        {shown.map((network, index) => (
          <VStack key={network.ssid} spacing={0}>
            {index > 0 ? (
              <Divider modifiers={[padding({ leading: 52 })]} />
            ) : null}
            <NetworkRow
              network={network}
              selected={selected?.ssid === network.ssid}
              // Tapping the picked one again goes back to the list.
              onPress={() => choose(selected ? null : network)}
            />
          </VStack>
        ))}
        {rest.length ? (
          <>
            <Divider modifiers={[padding({ leading: 52 })]} />
            <Menu
              label={
                <HStack
                  spacing={12}
                  modifiers={[
                    padding({ horizontal: 16, vertical: 13 }),
                    frame({ maxWidth: FILL }),
                  ]}
                >
                  <Image
                    systemName="ellipsis.circle"
                    modifiers={[font({ size: 18 }), frame({ width: 24 })]}
                  />
                  <Text>{`All Networks (${flow.networks.length})`}</Text>
                  <Spacer />
                  <Image
                    systemName="chevron.up.chevron.down"
                    modifiers={[
                      font({ textStyle: "footnote" }),
                      foregroundStyle({
                        type: "hierarchical",
                        style: "tertiary",
                      }),
                    ]}
                  />
                </HStack>
              }
            >
              {rest.map((network) => (
                <Button
                  key={network.ssid}
                  label={network.ssid}
                  systemImage={
                    selected?.ssid === network.ssid
                      ? "checkmark"
                      : signalSymbol(network.signal)
                  }
                  onPress={() => choose(network)}
                />
              ))}
            </Menu>
          </>
        ) : null}
        {shown.length === 0 ? (
          <Text
            modifiers={[
              padding({ all: 16 }),
              foregroundStyle({ type: "hierarchical", style: "secondary" }),
            ]}
          >
            No networks found. Rescan below.
          </Text>
        ) : null}
      </VStack>

      {selected && secured ? (
        <SecureField
          placeholder={`Password for ${selected.ssid}`}
          onTextChange={setPassword}
          modifiers={[
            padding({ horizontal: 20, vertical: 16 }),
            glassEffect({ glass: { variant: "regular" }, shape: "capsule" }),
            textContentType("password"),
            submitLabel("join"),
          ]}
        />
      ) : null}

      {selected ? (
        <Primary
          label={`Join “${selected.ssid}”`}
          busy={flow.busy}
          onPress={() => void flow.join(selected.ssid, password)}
        />
      ) : (
        <Secondary label="Rescan" onPress={() => void flow.scan()} />
      )}
      <ErrorLine message={flow.error} />
      {onSkipToPair ? (
        <Secondary
          label="Already Online? Pair with Code"
          onPress={onSkipToPair}
        />
      ) : null}
    </>
  );
}

/**
 * A round glass button in the card's corner. The symbol is its own `Image`:
 * a glass button given only `systemImage` draws its circle without the glyph.
 */
export function CornerButton({
  symbol,
  label,
  onPress,
}: {
  symbol: SFSymbol;
  label: string;
  onPress: () => void;
}) {
  return (
    <Button
      onPress={onPress}
      modifiers={[
        buttonStyle("glass"),
        controlSize("large"),
        accessibilityLabel(label),
      ]}
    >
      <Image
        systemName={symbol}
        modifiers={[
          font({ textStyle: "body", weight: "semibold" }),
          foregroundStyle(palette.onSurface),
          frame({ height: 22 }),
        ]}
      />
    </Button>
  );
}

/** The step's symbol, large in the accent, over a centred title and line. */
export function Heading({
  symbol,
  title,
  body,
}: {
  symbol: SFSymbol;
  title: string;
  body: string;
}) {
  return (
    <VStack spacing={10} modifiers={[frame({ maxWidth: FILL })]}>
      <Image
        systemName={symbol}
        modifiers={[
          font({ size: 54, weight: "regular" }),
          foregroundStyle(palette.primary),
          padding({ bottom: 4 }),
        ]}
      />
      <Text
        modifiers={[
          font({ textStyle: "title2", weight: "bold" }),
          multilineTextAlignment("center"),
        ]}
      >
        {title}
      </Text>
      <Text
        modifiers={[
          font({ textStyle: "subheadline" }),
          multilineTextAlignment("center"),
          foregroundStyle({ type: "hierarchical", style: "secondary" }),
        ]}
      >
        {body}
      </Text>
    </VStack>
  );
}

export function NetworkRow({
  network,
  selected,
  onPress,
}: {
  network: WifiNetwork;
  selected: boolean;
  onPress: () => void;
}) {
  const open = /open|none/i.test(network.security);
  return (
    <Button onPress={onPress} modifiers={[buttonStyle("plain")]}>
      <HStack
        spacing={12}
        modifiers={[
          padding({ horizontal: 16, vertical: 13 }),
          frame({ maxWidth: FILL }),
        ]}
      >
        <Image
          systemName={selected ? "checkmark" : signalSymbol(network.signal)}
          modifiers={[
            font({ size: 18, weight: selected ? "bold" : "regular" }),
            foregroundStyle(
              selected
                ? palette.primary
                : { type: "hierarchical", style: "primary" },
            ),
            frame({ width: 24 }),
          ]}
        />
        <Text
          modifiers={[
            lineLimit(1),
            font({ weight: selected ? "semibold" : "regular" }),
          ]}
        >
          {network.ssid}
        </Text>
        <Spacer />
        {open ? null : (
          <Image
            systemName="lock.fill"
            modifiers={[
              font({ textStyle: "caption" }),
              foregroundStyle({ type: "hierarchical", style: "secondary" }),
            ]}
          />
        )}
      </HStack>
    </Button>
  );
}

export function Primary({
  label,
  onPress,
  busy,
  disabled,
}: {
  label: string;
  onPress: () => void;
  busy?: boolean;
  disabled?: boolean;
}) {
  return (
    <Button
      onPress={disabled || busy ? undefined : onPress}
      modifiers={[
        buttonStyle("glassProminent"),
        controlSize("large"),
        frame({ maxWidth: FILL }),
        disabledModifier(!!disabled),
      ]}
    >
      {busy ? (
        <ButtonSpinner />
      ) : (
        <Text
          modifiers={[
            font({ weight: "semibold" }),
            frame({ maxWidth: FILL }),
            lineLimit(1),
          ]}
        >
          {label}
        </Text>
      )}
    </Button>
  );
}

export function Secondary({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    // A full-width, 44pt target: as bare text the button only took taps on the
    // glyphs themselves, and missed most of them.
    <Button onPress={onPress} modifiers={[buttonStyle("borderless")]}>
      <Text
        modifiers={[
          font({ weight: "medium" }),
          foregroundStyle(palette.primary),
          frame({ maxWidth: FILL, minHeight: 44 }),
          contentShape(shapes.rectangle()),
        ]}
      >
        {label}
      </Text>
    </Button>
  );
}

export function ErrorLine({ message }: { message: string }) {
  if (!message) return null;
  return (
    <Text
      modifiers={[
        font({ textStyle: "footnote" }),
        multilineTextAlignment("center"),
        foregroundStyle(palette.error),
      ]}
    >
      {message}
    </Text>
  );
}

/** A weak network is flagged; anything usable is plain Wi-Fi, as Settings shows. */
export function signalSymbol(signal: number): SFSymbol {
  // The screen reports signal as 0–100.
  return signal >= 20 ? "wifi" : "wifi.exclamationmark";
}
