import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { useState } from "react";
import { Linking, StyleSheet, useWindowDimensions, View } from "react-native";
import {
  Button,
  Divider,
  Host,
  HStack,
  Image,
  ProgressView,
  ScrollView,
  Spacer,
  Text,
  TextField,
  useNativeState,
  VStack,
} from "@expo/ui/swift-ui";
import {
  accessibilityLabel,
  Animation,
  animation,
  background,
  autocorrectionDisabled,
  buttonStyle,
  font,
  foregroundStyle,
  frame,
  glassEffect,
  lineLimit,
  multilineTextAlignment,
  padding,
  shapes,
  submitLabel,
  textInputAutocapitalization,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import { PAIRING_CODE_LENGTH, type WifiNetwork } from "@/lib/api";
import { usePalette } from "@/theme/use-palette";
import {
  setupFlow,
  type AddScreenViewProps,
  type SetupFlow,
} from "../add-screen-view-types";
import { CodeBoxes } from "./code-boxes";
import { CornerButton, ErrorLine, Heading, Primary, Secondary, WifiStep } from "./wifi-step";
import { FILL } from "./shared";

/** Success keeps the system green, never the accent. */
const DONE = "#34c759";
const TURN = Animation.spring({ duration: 0.35, bounce: 0.1 });
/** The card's inset from the screen, and the content's inset from the card. */
const SHEET_INSET = 8;
const PADDING = 24;

/**
 * Adding a screen on iOS, as one floating card over the app — the way a new
 * pair of AirPods is set up. It carries the whole flow and changes in place:
 *
 * 1. **Find** — over Bluetooth: screens close by, or the system's own card on
 *    iOS 18. Then **Check the code** the TV shows, unless the organization
 *    was expecting the screen.
 *    Or, "Set Up Another Way": **Connect** — join the screen's NEXIQ-XXXX
 *    setup network (the app asks iOS to, with the details from the TV's QR
 *    code) and give the PIN.
 * 2. **Wi-Fi** — the screen's nearby networks; pick one, give the password,
 *    and it joins and adds itself to the fleet (a claim intent).
 * 3. **Pair** — for a screen already online, or a claim that didn't go
 *    through: the code it shows goes in the boxes.
 * 4. **Done** — it's in the fleet.
 *
 * One symbol, one title, one line and one prominent action per step, with the
 * close button in the corner, as system setup cards are.
 */
export function AddScreenView(props: AddScreenViewProps) {
  const palette = usePalette();
  const { pairing, ble, mode, onModeChange, onClose, onViewScreen } = props;
  const { reducedMotion } = useAccessibilityPreferences();
  const { width } = useWindowDimensions();
  const contentWidth = width - SHEET_INSET * 2 - PADDING * 2;
  const flow = setupFlow(props);
  const { step } = flow;
  const otherWay = () => onModeChange("wifi");
  // The network picked on the Wi-Fi step. Held here so the corner's back
  // button can return to the list.
  const [network, setNetwork] = useState<WifiNetwork | null>(null);

  return (
    <View style={styles.fill}>
      <Host style={styles.fill} colorScheme={palette.scheme}>
        <VStack spacing={0} modifiers={[tint(palette.primary)]}>
          <ScrollView>
            <VStack
              spacing={22}
              modifiers={[
                frame({ maxWidth: FILL }),
                padding({ horizontal: PADDING, bottom: 24 }),
                ...(!reducedMotion ? [animation(TURN, stepIndex(step))] : []),
              ]}
            >
              {/* Inside the scroll view: a strip along the card's top edge
                      belongs to the sheet's drag gesture, and buttons there
                      never got the tap. */}
              <HStack
                modifiers={[frame({ maxWidth: FILL }), padding({ top: 16 })]}
              >
                {step === "pair" && !flow.paired ? (
                  <CornerButton
                    symbol="chevron.left"
                    label="Back"
                    onPress={flow.backToWifi}
                  />
                ) : step === "wifi" && network ? (
                  <CornerButton
                    symbol="chevron.left"
                    label="Back"
                    onPress={() => setNetwork(null)}
                  />
                ) : null}
                <Spacer />
                <CornerButton symbol="xmark" label="Close" onPress={onClose} />
              </HStack>
              {mode === "ble" && step === "find" ? (
                <FindStep ble={ble} onOtherWay={otherWay} />
              ) : null}
              {mode === "ble" && step === "connecting" ? (
                <ConnectingStep ble={ble} />
              ) : null}
              {mode === "ble" && step === "confirm" ? (
                <ConfirmStep ble={ble} onOtherWay={otherWay} />
              ) : null}
              {step === "connect" ? (
                <ConnectStep
                  pairing={pairing}
                  onBluetooth={
                    ble.available ? () => onModeChange("ble") : undefined
                  }
                />
              ) : null}
              {step === "wifi" ? (
                <WifiStep
                  flow={flow}
                  selected={network}
                  onSelect={setNetwork}
                  onSkipToPair={flow.skipToPair}
                />
              ) : null}
              {step === "joining" ? <JoiningStep flow={flow} /> : null}
              {step === "pair" ? (
                <PairStep flow={flow} width={contentWidth} />
              ) : null}
              {step === "recovery-ready" ? (
                <>
                  <Heading
                    symbol="checkmark.circle.fill"
                    title="Recovery Wi-Fi Is Ready"
                    body="The screen can download its repair. Keep it powered on, then add it again after it restarts."
                  />
                  <Button onPress={onClose}>
                    <Text>Done</Text>
                  </Button>
                </>
              ) : null}
              {step === "done" && flow.paired ? (
                <DoneStep
                  name={flow.paired.name}
                  onView={() => flow.paired && onViewScreen(flow.paired.id)}
                  onDone={onClose}
                />
              ) : null}
            </VStack>
          </ScrollView>
        </VStack>
      </Host>
    </View>
  );
}

// ── Steps ──────────────────────────────────────────────────

type Ble = AddScreenViewProps["ble"];

/**
 * Screens close by, over Bluetooth. The TV says "Bring your phone close";
 * the nearest screen comes first. The sheet scans as it opens, so it needs no
 * button for the system's accessory card as well.
 */
function FindStep({ ble, onOtherWay }: { ble: Ble; onOtherWay: () => void }) {
  if (ble.blocked) {
    return (
      <>
        <Heading
          symbol="iphone.radiowaves.left.and.right"
          title="Turn On Bluetooth"
          body="NEXIQ finds screens near you over Bluetooth. Turn it on, or allow NEXIQ to use it in Settings."
        />
        <Primary
          label="Open Settings"
          onPress={() => void Linking.openSettings()}
        />
        <Secondary label="Try Again" onPress={() => void ble.find()} />
        <ErrorLine message={ble.error} />
        <Secondary label="Set Up Another Way" onPress={onOtherWay} />
      </>
    );
  }
  const screens = ble.nearby;
  return (
    <>
      <Heading
        symbol="iphone.radiowaves.left.and.right"
        title="Bring Your Phone Close"
        body="Hold your phone near the new screen. It appears here when it's close by."
      />
      {screens.length ? (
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
          {screens.map((screen, index) => (
            <VStack key={screen.id} spacing={0}>
              {index > 0 ? (
                <Divider modifiers={[padding({ leading: 52 })]} />
              ) : null}
              <Button
                onPress={() => void ble.connect(screen.id)}
                modifiers={[buttonStyle("plain")]}
              >
                <HStack
                  spacing={12}
                  modifiers={[
                    padding({ horizontal: 16, vertical: 13 }),
                    frame({ maxWidth: FILL }),
                  ]}
                >
                  <Image
                    systemName="tv"
                    modifiers={[font({ size: 18 }), frame({ width: 24 })]}
                  />
                  <Text modifiers={[lineLimit(1)]}>{screen.name}</Text>
                  <Spacer />
                  <Text
                    modifiers={[
                      font({ textStyle: "footnote" }),
                      foregroundStyle({
                        type: "hierarchical",
                        style: "secondary",
                      }),
                    ]}
                  >
                    Set Up
                  </Text>
                </HStack>
              </Button>
            </VStack>
          ))}
        </VStack>
      ) : (
        <ProgressView />
      )}
      <ErrorLine message={ble.error} />
      <Secondary label="Set Up Another Way" onPress={onOtherWay} />
    </>
  );
}

function ConnectingStep({ ble }: { ble: Ble }) {
  return (
    <>
      <Heading
        symbol="iphone.radiowaves.left.and.right"
        title="Connecting…"
        body={
          ble.screen
            ? `Connecting to ${ble.screen.name}. Keep your phone close.`
            : "Keep your phone close to the screen."
        }
      />
      <ProgressView />
    </>
  );
}

/**
 * The four digits the TV shows. Matching codes prove the phone is talking to
 * the screen in front of the person, and to nothing in between.
 */
function ConfirmStep({
  ble,
  onOtherWay,
}: {
  ble: Ble;
  onOtherWay: () => void;
}) {
  return (
    <>
      <Heading
        symbol="number"
        title="Check the Code"
        body={`Make sure ${ble.screen?.name || "the screen"} shows this code.`}
      />
      <Text
        modifiers={[
          font({ size: 52, weight: "bold", design: "rounded" }),
          accessibilityLabel(`Code ${ble.code.split("").join(" ")}`),
        ]}
      >
        {ble.code.split("").join(" ")}
      </Text>
      <Primary
        label="It Matches"
        busy={ble.busy}
        onPress={() => void ble.confirm()}
      />
      <Secondary label="It Doesn't Match" onPress={() => void ble.reject()} />
      <ErrorLine message={ble.error} />
      <Secondary label="Set Up Another Way" onPress={onOtherWay} />
    </>
  );
}

/** The setup network and PIN: from the TV's QR code, or typed. */
function ConnectStep({
  pairing,
  onBluetooth,
}: {
  pairing: AddScreenViewProps["pairing"];
  onBluetooth?: () => void;
}) {
  const { link } = pairing;
  if (pairing.busy) {
    return (
      <>
        <Heading
          symbol="wifi"
          title="Connecting to the Screen"
          body={link.ssid ? `Joining ${link.ssid}…` : "Reaching the screen…"}
        />
        <ProgressView />
      </>
    );
  }
  const field = (
    placeholder: string,
    value: string,
    onChange: (v: string) => void,
  ) => (
    <LinkField placeholder={placeholder} initial={value} onChange={onChange} />
  );
  return (
    <>
      <Heading
        symbol="tv.badge.wifi"
        title="Connect to the Screen"
        body={
          pairing.canJoin
            ? "Scan the code on the TV with the Camera, or type what it shows."
            : "In Settings › Wi-Fi, join the network the TV shows with its password. Then enter the PIN."
        }
      />
      {pairing.canJoin ? (
        <>
          {field("Network (NEXIQ-XXXX)", link.ssid, (ssid) =>
            pairing.setLink({ ssid: ssid.trim() }),
          )}
          {field("Password", link.psk, (psk) =>
            pairing.setLink({ psk: psk.trim().toUpperCase() }),
          )}
        </>
      ) : null}
      {field("PIN", link.pin, (pin) => pairing.setLink({ pin: pin.trim() }))}
      <Primary
        label="Connect"
        disabled={link.pin.length !== 6}
        onPress={() => void pairing.connect()}
      />
      {pairing.unreachable ? (
        <Secondary
          label="Open Settings"
          onPress={() => void Linking.openSettings()}
        />
      ) : null}
      <ErrorLine message={pairing.error} />
      <Secondary
        label="Already Online? Pair with Code"
        onPress={pairing.skipToPair}
      />
      {onBluetooth ? (
        <Secondary label="Set Up with Bluetooth" onPress={onBluetooth} />
      ) : null}
    </>
  );
}

function JoiningStep({ flow }: { flow: SetupFlow }) {
  return (
    <>
      <Heading
        symbol="antenna.radiowaves.left.and.right"
        title="Connecting…"
        body={
          flow.mode === "ble"
            ? "The screen is joining your network and adding itself to your fleet. This can take a minute."
            : "The screen is joining your network and adding itself to your fleet. This can take a minute; your phone goes back to its own network meanwhile."
        }
      />
      <ProgressView />
      <Secondary label="Cancel" onPress={flow.backToWifi} />
    </>
  );
}

function PairStep({ flow, width }: { flow: SetupFlow; width: number }) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const ready = code.length === PAIRING_CODE_LENGTH;

  return (
    <>
      <Heading
        symbol="tv.badge.wifi"
        title="Pair Your Screen"
        body="Enter the 8-character code the screen shows, such as 7KQ4-M2XP."
      />
      <CodeBoxes
        length={PAIRING_CODE_LENGTH}
        width={width}
        initialValue=""
        autoFocus
        onChangeText={setCode}
      />
      <TextField
        placeholder="Name (optional), e.g. Lobby Menu"
        onTextChange={setName}
        modifiers={[
          padding({ horizontal: 20, vertical: 16 }),
          glassEffect({ glass: { variant: "regular" }, shape: "capsule" }),
          textInputAutocapitalization("words"),
          autocorrectionDisabled(),
          submitLabel("done"),
        ]}
      />
      <Primary
        label="Pair Screen"
        busy={flow.busy}
        disabled={!ready}
        onPress={() => void flow.pair(code, name)}
      />
      <ErrorLine message={flow.error} />
    </>
  );
}

function DoneStep({
  name,
  onView,
  onDone,
}: {
  name: string;
  onView: () => void;
  onDone: () => void;
}) {
  return (
    <>
      <VStack spacing={14} modifiers={[padding({ top: 12 })]}>
        <Image
          systemName="checkmark.circle.fill"
          modifiers={[font({ size: 64 }), foregroundStyle(DONE)]}
        />
        <Text
          modifiers={[
            font({ textStyle: "title2", weight: "bold" }),
            multilineTextAlignment("center"),
          ]}
        >
          {`${name} Is Ready`}
        </Text>
        <Text
          modifiers={[
            multilineTextAlignment("center"),
            foregroundStyle({ type: "hierarchical", style: "secondary" }),
          ]}
        >
          It&apos;s in your fleet and will start playing its content.
        </Text>
      </VStack>
      <Primary label="View Screen" onPress={onView} />
      <Secondary label="Done" onPress={onDone} />
    </>
  );
}

// ── Pieces ─────────────────────────────────────────────────

/** A capsule field that starts with a value (from the TV's QR code). */
function LinkField({
  placeholder,
  initial,
  onChange,
}: {
  placeholder: string;
  initial: string;
  onChange: (text: string) => void;
}) {
  const palette = usePalette();
  const { reducedTransparency } = useAccessibilityPreferences();
  const text = useNativeState(initial);
  return (
    <TextField
      placeholder={placeholder}
      text={text}
      onTextChange={onChange}
      modifiers={[
        padding({ horizontal: 20, vertical: 16 }),
        reducedTransparency ? background(palette.surfaceContainerHigh, shapes.capsule()) : glassEffect({ glass: { variant: "regular" }, shape: "capsule" }),
        textInputAutocapitalization("never"),
        autocorrectionDisabled(),
      ]}
    />
  );
}

function stepIndex(step: string): number {
  return [
    "find",
    "connecting",
    "confirm",
    "connect",
    "wifi",
    "joining",
    "pair",
    "done",
  ].indexOf(step);
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
});
