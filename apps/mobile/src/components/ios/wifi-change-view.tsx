import { useState } from "react";
import { Linking, StyleSheet, View } from "react-native";
import {
  Host,
  HStack,
  ProgressView,
  ScrollView,
  SecureField,
  Spacer,
  TextField,
  VStack,
} from "@expo/ui/swift-ui";
import {
  Animation,
  animation,
  autocorrectionDisabled,
  frame,
  glassEffect,
  padding,
  submitLabel,
  textContentType,
  textInputAutocapitalization,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import type { WifiNetwork } from "@/lib/api";
import { wifiFailure } from "@/lib/use-wifi-change";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
import { AT_THE_TV, type WifiChangeViewProps } from "../wifi-change-view-types";
import { FILL } from "./shared";
import { CornerButton, ErrorLine, Heading, Primary, Secondary, WifiStep } from "./wifi-step";

const TURN = Animation.easeInOut({ duration: 0.3 });
const PADDING = 24;
const STEPS = ["error", "finding", "networks", "manual", "unreachable", "switching", "done", "failed"];

/**
 * Changing a screen's Wi-Fi on iOS: the same floating card as adding one
 * (`add-screen-view.tsx`), changing in place. Close by, it lists the networks
 * the screen sees; otherwise the person types one for the cloud to pass on.
 * Then it follows the screen until it's on the new network, or back on its
 * old one.
 */
export function WifiChangeView({ wifi, screenName, loadError, onClose }: WifiChangeViewProps) {
  const [network, setNetwork] = useState<WifiNetwork | null>(null);
  // Close by, but the network isn't listed: type it, still over Bluetooth.
  const [typing, setTyping] = useState(false);
  const step = loadError ? "error" : wifi.step;
  const back =
    step === "networks" && (network || typing) ? () => (typing ? setTyping(false) : setNetwork(null)) : null;

  return (
    <View style={styles.fill}>
      <Host style={styles.fill} colorScheme={resolvedScheme()}>
        <VStack spacing={0} modifiers={[tint(palette.primary)]}>
          <ScrollView>
            <VStack
              spacing={22}
              modifiers={[
                frame({ maxWidth: FILL }),
                padding({ horizontal: PADDING, bottom: 24 }),
                animation(TURN, STEPS.indexOf(step)),
              ]}
            >
              {/* Inside the scroll view: the card's top edge belongs to the
                  sheet's drag gesture, and buttons there get no taps. */}
              <HStack modifiers={[frame({ maxWidth: FILL }), padding({ top: 16 })]}>
                {back ? <CornerButton symbol="chevron.left" label="Back" onPress={back} /> : null}
                <Spacer />
                <CornerButton symbol="xmark" label="Close" onPress={onClose} />
              </HStack>
              {step === "error" ? (
                <>
                  <Heading symbol="wifi.exclamationmark" title="Can’t Reach This Screen" body={loadError} />
                  <Secondary label="Close" onPress={onClose} />
                </>
              ) : null}
              {step === "finding" ? (
                <>
                  <Heading
                    symbol="iphone.radiowaves.left.and.right"
                    title={`Looking for ${screenName}`}
                    body="Keep your phone near the screen."
                  />
                  <ProgressView />
                </>
              ) : null}
              {step === "networks" && !typing ? (
                <>
                  <WifiStep
                    flow={{ ...wifi, screenName, join: (ssid, password) => wifi.join(ssid, password) }}
                    selected={network}
                    onSelect={setNetwork}
                  />
                  {network ? null : <Secondary label="Join Another Network" onPress={() => setTyping(true)} />}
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
                    symbol="iphone.radiowaves.left.and.right"
                    title={`Bring Your Phone Near ${screenName}`}
                    body={`It's offline, so it can only be reached over Bluetooth. Stand next to it and try again. ${AT_THE_TV}`}
                  />
                  <Primary label="Try Again" onPress={() => void wifi.start()} />
                  <Secondary label="Open Settings" onPress={() => void Linking.openSettings()} />
                  <ErrorLine message={wifi.error} />
                </>
              ) : null}
              {step === "switching" ? (
                <>
                  <Heading
                    symbol="antenna.radiowaves.left.and.right"
                    title={`Switching to ${wifi.target}…`}
                    body="If the screen can't reach the internet through it, it goes back to its old network. This can take a minute."
                  />
                  <ProgressView />
                </>
              ) : null}
              {step === "done" && wifi.outcome ? (
                <>
                  <Heading
                    symbol="checkmark.circle"
                    title={`${screenName} Is on ${wifi.outcome.ssid}`}
                    body="It's connected and reaching the cloud."
                  />
                  <Primary label="Done" onPress={onClose} />
                </>
              ) : null}
              {step === "failed" && wifi.outcome ? (
                <>
                  <Heading symbol="wifi.slash" title="Wi-Fi Wasn’t Changed" body={wifiFailure(wifi.outcome)} />
                  <Primary
                    label="Try Again"
                    onPress={() => {
                      setNetwork(null);
                      setTyping(false);
                      void wifi.start();
                    }}
                  />
                  <Secondary label="Done" onPress={onClose} />
                </>
              ) : null}
            </VStack>
          </ScrollView>
        </VStack>
      </Host>
    </View>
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
        symbol="wifi"
        title="Change Wi-Fi"
        body={
          nearby
            ? `Type the network's name and password. ${screenName} will join it, and stay on its old network if it can't.`
            : `${screenName} isn't close, so this goes through the internet. Only the screen can read the password.`
        }
      />
      <TextField
        placeholder="Network Name"
        onTextChange={setSsid}
        modifiers={[
          padding({ horizontal: 20, vertical: 16 }),
          glassEffect({ glass: { variant: "regular" }, shape: "capsule" }),
          textInputAutocapitalization("never"),
          autocorrectionDisabled(),
        ]}
      />
      <SecureField
        placeholder="Password"
        onTextChange={setPassword}
        modifiers={[
          padding({ horizontal: 20, vertical: 16 }),
          glassEffect({ glass: { variant: "regular" }, shape: "capsule" }),
          textContentType("password"),
          submitLabel("join"),
        ]}
      />
      <Primary label={name ? `Join “${name}”` : "Join"} busy={busy} disabled={!name} onPress={() => onJoin(name, password)} />
      <ErrorLine message={error} />
      {onBluetooth ? <Secondary label="Next to the Screen? Use Bluetooth" onPress={onBluetooth} /> : null}
    </>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
});
