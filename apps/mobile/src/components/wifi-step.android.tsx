import { useState } from "react";
import {
  Column,
  Icon,
  LoadingIndicator,
  Text,
  TextButton,
} from "@expo/ui/jetpack-compose";
import { fillMaxWidth, padding } from "@expo/ui/jetpack-compose/modifiers";
import type { WifiNetwork } from "@/lib/api";
import { typeScale } from "@/constants/m3";
import { palette } from "@/theme/material";
import { M3Button, M3Row } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import { IconBlob, type BlobShape } from "@/components/m3/cards.android";

// The Wi-Fi step and the pieces Android's setup sheets share: adding a
// screen (add-screen-view.android.tsx) and changing a screen's Wi-Fi
// (wifi-change-view.android.tsx).

/** Networks listed before "Show all". */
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
  /** Setup only: "Already online? Pair with code". */
  onSkipToPair?: () => void;
}) {
  const [password, setPassword] = useState("");
  const [showAll, setShowAll] = useState(false);
  // Once a network is picked it stands alone, with its password, until the
  // person goes back to the list (the sheet's back arrow, or the row again).
  const listed = selected
    ? [selected]
    : showAll
      ? flow.networks
      : flow.networks.slice(0, SHOWN);
  const choose = (network: WifiNetwork | null) => {
    onSelect(network);
    setPassword("");
  };
  const secured = selected ? !/open|none/i.test(selected.security) : false;

  if (flow.scanning) {
    return (
      <>
        <Heading
          icon={require("@/assets/icons/wifi.xml")}
          shape="cookie"
          title="Looking for the player"
          body="Reading nearby networks from the player…"
        />
        <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
          <LoadingIndicator color={palette.primary} />
        </Column>
      </>
    );
  }

  return (
    <>
      <Heading
        icon={require("@/assets/icons/wifi.xml")}
        shape="cookie"
        title="Choose a network"
        body={`${flow.screenName} will join it and stay connected.`}
      />
      <Column
        modifiers={[fillMaxWidth()]}
        verticalArrangement={{ spacedBy: 2 }}
      >
        {listed.map((network, index) => (
          <M3Row
            key={network.ssid}
            index={index}
            count={listed.length}
            title={network.ssid}
            meta={/open|none/i.test(network.security) ? "Open" : "Secured"}
            leadingIcon={wifiIcon(network.signal)}
            // Tapping the picked one again goes back to the list.
            onPress={() => choose(selected ? null : network)}
            trailing={
              selected?.ssid === network.ssid ? (
                <Icon
                  source={require("@/assets/icons/check.xml")}
                  size={24}
                  tint={palette.primary}
                />
              ) : undefined
            }
          />
        ))}
      </Column>
      {!selected && !showAll && flow.networks.length > SHOWN ? (
        <Link
          label={`Show all ${flow.networks.length} networks`}
          onPress={() => setShowAll(true)}
        />
      ) : null}

      {selected && secured ? (
        <M3Field
          label={`Password for ${selected.ssid}`}
          secure
          keyboard="password"
          onChangeText={setPassword}
        />
      ) : null}

      {selected ? (
        <M3Button
          title={`Join ${selected.ssid}`}
          loading={flow.busy}
          onPress={() => void flow.join(selected.ssid, password)}
        />
      ) : (
        <M3Button
          title="Scan again"
          variant="outlined"
          onPress={() => void flow.scan()}
        />
      )}
      <ErrorLine message={flow.error} />
      {onSkipToPair ? (
        <Options
          items={[
            {
              label: "Already online? Pair with code",
              meta: "For a screen that's on the internet already",
              icon: require("@/assets/icons/tv_signin.xml"),
              onPress: onSkipToPair,
            },
          ]}
        />
      ) : null}
    </>
  );
}

/** The step's Expressive shape over a centred title and line. */
export function Heading({
  icon,
  shape,
  title,
  body,
}: {
  icon: number;
  shape: BlobShape;
  title: string;
  body: string;
}) {
  return (
    <Column
      modifiers={[fillMaxWidth(), padding(0, 4, 0, 4)]}
      horizontalAlignment="center"
      verticalArrangement={{ spacedBy: 10 }}
    >
      <IconBlob icon={icon} shape={shape} emphasis size={88} />
      <Text
        style={{ ...typeScale.headlineMedium, textAlign: "center" }}
        color={palette.onSurface}
      >
        {title}
      </Text>
      <Text
        style={{ ...typeScale.bodyMedium, textAlign: "center" }}
        color={palette.onSurfaceVariant}
      >
        {body}
      </Text>
    </Column>
  );
}

/** Another way to go from a step. */
export interface Option {
  label: string;
  meta?: string;
  icon: number;
  onPress: () => void;
}

/**
 * The other ways from a step, as a connected group of rows with an icon and
 * a chevron, the way Material lists its choices, instead of text buttons.
 */
export function Options({ items }: { items: Option[] }) {
  if (!items.length) return null;
  return (
    <Column modifiers={[fillMaxWidth(), padding(0, 8, 0, 0)]} verticalArrangement={{ spacedBy: 2 }}>
      {items.map((item, index) => (
        <M3Row
          key={item.label}
          index={index}
          count={items.length}
          title={item.label}
          meta={item.meta}
          leadingIcon={item.icon}
          trailing={<Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSurfaceVariant} />}
          onPress={item.onPress}
        />
      ))}
    </Column>
  );
}

export function Link({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
      <TextButton onClick={onPress} colors={{ contentColor: palette.primary }}>
        <Text style={typeScale.labelLarge}>{label}</Text>
      </TextButton>
    </Column>
  );
}

export function ErrorLine({ message }: { message: string }) {
  if (!message) return null;
  return (
    <Text
      style={{ ...typeScale.bodyMedium, textAlign: "center" }}
      color={palette.error}
    >
      {message}
    </Text>
  );
}

/** A five-step ramp over the screen's signal (0–100). */
export function wifiIcon(signal: number): number {
  if (signal >= 75) return require("@/assets/icons/signal_wifi_4_bar.xml");
  if (signal >= 55) return require("@/assets/icons/network_wifi_3_bar.xml");
  if (signal >= 35) return require("@/assets/icons/network_wifi_2_bar.xml");
  if (signal >= 15) return require("@/assets/icons/network_wifi_1_bar.xml");
  return require("@/assets/icons/signal_wifi_0_bar.xml");
}
