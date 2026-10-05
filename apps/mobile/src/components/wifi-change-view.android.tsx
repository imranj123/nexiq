import { useRef, useState } from "react";
import { Linking } from "react-native";
import {
  Column,
  Host,
  Icon,
  IconButton,
  LoadingIndicator,
  ModalBottomSheet,
  type ModalBottomSheetRef,
} from "@expo/ui/jetpack-compose";
import { fillMaxWidth, imePadding, padding, verticalScroll } from "@expo/ui/jetpack-compose/modifiers";
import type { WifiNetwork } from "@/lib/api";
import { wifiFailure } from "@/lib/use-wifi-change";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
import { M3Button } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import { AT_THE_TV, type WifiChangeViewProps } from "./wifi-change-view-types";
import { ErrorLine, Heading, Link, WifiStep } from "./wifi-step.android";

/**
 * Changing a screen's Wi-Fi on Android: a Material 3 bottom sheet over the
 * screen's page, in the same steps as adding a screen. Close by, it lists the
 * networks the screen sees; otherwise the person types one for the cloud to
 * pass on. Then it follows the screen until it's on the new network, or back
 * on its old one.
 */
export function WifiChangeView({ wifi, screenName, loadError, onClose }: WifiChangeViewProps) {
  const sheet = useRef<ModalBottomSheetRef>(null);
  const [network, setNetwork] = useState<WifiNetwork | null>(null);
  // Close by, but the network isn't listed: type it, still over Bluetooth.
  const [typing, setTyping] = useState(false);

  // Animates the sheet away before the route closes, as a swipe would.
  const close = () => {
    const host = sheet.current;
    if (!host) {
      onClose();
      return;
    }
    void host
      .hide()
      .catch(() => {})
      .finally(onClose);
  };

  const step = loadError ? "error" : wifi.step;
  const back =
    step === "networks" && (network || typing) ? () => (typing ? setTyping(false) : setNetwork(null)) : null;

  return (
    <Host style={{ flex: 1 }} colorScheme={resolvedScheme()}>
      <ModalBottomSheet
        ref={sheet}
        onDismissRequest={onClose}
        skipPartiallyExpanded
        containerColor={palette.surfaceContainerLow}
        contentColor={palette.onSurface}
      >
        <Column
          modifiers={[fillMaxWidth(), padding(24, 0, 24, 28), imePadding(), verticalScroll()]}
          verticalArrangement={{ spacedBy: 16 }}
        >
          {back ? (
            <IconButton onClick={back} colors={{ contentColor: palette.onSurface }}>
              <Icon source={require("@/assets/icons/arrow_back.xml")} size={24} />
            </IconButton>
          ) : null}
          {step === "error" ? (
            <>
              <Heading
                icon={require("@/assets/icons/error.xml")}
                shape="cookie"
                title="Can't reach this screen"
                body={loadError}
              />
              <M3Button title="Close" variant="outlined" onPress={close} />
            </>
          ) : null}
          {step === "finding" ? (
            <>
              <Heading
                icon={require("@/assets/icons/bluetooth_searching.xml")}
                shape="cookie"
                title={`Looking for ${screenName}`}
                body="Keep your phone near the screen."
              />
              <Spinner />
            </>
          ) : null}
          {step === "networks" && !typing ? (
            <>
              <WifiStep
                flow={{ ...wifi, screenName, join: (ssid, password) => wifi.join(ssid, password) }}
                selected={network}
                onSelect={setNetwork}
              />
              {network ? null : <Link label="Join another network" onPress={() => setTyping(true)} />}
            </>
          ) : null}
          {(step === "networks" && typing) || step === "manual" ? (
            <TypeNetwork
              screenName={screenName}
              nearby={step === "networks"}
              busy={wifi.busy}
              error={wifi.error}
              onJoin={(ssid, password) => void wifi.join(ssid, password, step === "networks")}
              onBluetooth={step === "manual" ? () => void wifi.start() : undefined}
            />
          ) : null}
          {step === "unreachable" ? (
            <>
              <Heading
                icon={require("@/assets/icons/bluetooth.xml")}
                shape="cookie"
                title={`Bring your phone near ${screenName}`}
                body={`It's offline, so it can only be reached over Bluetooth. Stand next to it and try again. ${AT_THE_TV}`}
              />
              <M3Button title="Try again" onPress={() => void wifi.start()} />
              <M3Button title="Open settings" variant="outlined" onPress={() => void Linking.openSettings()} />
              <ErrorLine message={wifi.error} />
            </>
          ) : null}
          {step === "switching" ? (
            <>
              <Heading
                icon={require("@/assets/icons/sensors.xml")}
                shape="clover"
                title={`Switching to ${wifi.target}…`}
                body="If the screen can't reach the internet through it, it goes back to its old network. This can take a minute."
              />
              <Spinner />
            </>
          ) : null}
          {step === "done" && wifi.outcome ? (
            <>
              <Heading
                icon={require("@/assets/icons/check_circle.xml")}
                shape="burst"
                title={`${screenName} is on ${wifi.outcome.ssid}`}
                body="It's connected and reaching the cloud."
              />
              <M3Button title="Done" onPress={close} />
            </>
          ) : null}
          {step === "failed" && wifi.outcome ? (
            <>
              <Heading
                icon={require("@/assets/icons/wifi_off.xml")}
                shape="cookie"
                title="Wi-Fi wasn't changed"
                body={wifiFailure(wifi.outcome)}
              />
              <M3Button
                title="Try again"
                onPress={() => {
                  setNetwork(null);
                  setTyping(false);
                  void wifi.start();
                }}
              />
              <M3Button title="Done" variant="outlined" onPress={close} />
            </>
          ) : null}
        </Column>
      </ModalBottomSheet>
    </Host>
  );
}

function Spinner() {
  return (
    <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
      <LoadingIndicator color={palette.primary} />
    </Column>
  );
}

/**
 * A network typed in: one the screen didn't list, or, when the screen isn't
 * close, the one the cloud passes on (sealed, so only the screen reads it).
 */
function TypeNetwork({
  screenName,
  nearby,
  busy,
  error,
  onJoin,
  onBluetooth,
}: {
  screenName: string;
  nearby: boolean;
  busy: boolean;
  error: string;
  onJoin: (ssid: string, password: string) => void;
  onBluetooth?: () => void;
}) {
  const [ssid, setSsid] = useState("");
  const [password, setPassword] = useState("");
  const name = ssid.trim();
  return (
    <>
      <Heading
        icon={require("@/assets/icons/wifi.xml")}
        shape="cookie"
        title="Change Wi-Fi"
        body={
          nearby
            ? `Type the network's name and password. ${screenName} will join it, and stay on its old network if it can't.`
            : `${screenName} isn't close, so this goes through the internet. Only the screen can read the password.`
        }
      />
      <M3Field label="Network name" onChangeText={setSsid} />
      <M3Field label="Password" secure keyboard="password" onChangeText={setPassword} onSubmit={() => name && onJoin(name, password)} />
      <M3Button title={name ? `Join ${name}` : "Join"} loading={busy} disabled={!name} onPress={() => onJoin(name, password)} />
      <ErrorLine message={error} />
      {onBluetooth ? <Link label="Next to the screen? Use Bluetooth" onPress={onBluetooth} /> : null}
    </>
  );
}
