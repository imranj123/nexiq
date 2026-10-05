import { useEffect, useRef, useState } from "react";
import { Linking } from "react-native";
import {
  Column,
  Host,
  Icon,
  IconButton,
  LoadingIndicator,
  ModalBottomSheet,
  type ModalBottomSheetRef,
  Text,
  TextButton,
} from "@expo/ui/jetpack-compose";
import {
  animateContentSize,
  fillMaxWidth,
  imePadding,
  padding,
  verticalScroll,
} from "@expo/ui/jetpack-compose/modifiers";
import { PAIRING_CODE_LENGTH, type WifiNetwork } from "@/lib/api";
import { typeScale } from "@/constants/m3";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
import { M3Button, M3Row } from "@/components/m3";
import { M3CodeField, M3Field } from "@/components/m3/fields";
import { IconBlob, type BlobShape } from "@/components/m3/cards.android";
import {
  setupFlow,
  type AddScreenViewProps,
  type SetupFlow,
} from "./add-screen-view-types";
import { SheetHandle } from "@/components/m3/sheet-handle.android";
import {
  allowScanning,
  canScan,
  scanSetupNetworks,
  type SetupNetwork,
} from "../../modules/nexiq-wifi";

/** Networks listed before "Show all". */
const SHOWN = 4;

/**
 * Adding a screen on Android: the same flow as iOS's floating card
 * (`ios/add-screen-view.tsx`), as a Material 3 modal bottom sheet over the
 * app — find it over Bluetooth (or "Set up another way": its setup network),
 * Wi-Fi, then done, changing in place. Each step leads with its own
 * Expressive shape, so the steps read as a sequence.
 */
export function AddScreenView(props: AddScreenViewProps) {
  const { pairing, ble, mode, onModeChange, onClose, onViewScreen } = props;
  const sheet = useRef<ModalBottomSheetRef>(null);
  const flow = setupFlow(props);
  const { step } = flow;
  const otherWay = () => onModeChange("wifi");
  // The network picked on the Wi-Fi step. Held here so the sheet's back
  // arrow can return to the list.
  const [network, setNetwork] = useState<WifiNetwork | null>(null);

  // Animates the sheet away before the route closes, as a swipe would.
  const close = (then?: () => void) => {
    const host = sheet.current;
    if (!host) {
      (then ?? onClose)();
      return;
    }
    void host
      .hide()
      .catch(() => {})
      .finally(() => (then ?? onClose)());
  };

  return (
    <Host style={{ flex: 1 }} colorScheme={resolvedScheme()}>
      <ModalBottomSheet
        ref={sheet}
        onDismissRequest={onClose}
        skipPartiallyExpanded
        containerColor={palette.surfaceContainerLow}
        contentColor={palette.onSurface}
        // A plain handle (SheetHandle): Material's ripple came out square.
        showDragHandle={false}
      >
        <SheetHandle />
        <Column
          modifiers={[
            // Grows and shrinks as the steps change, instead of jumping.
            animateContentSize(),
            fillMaxWidth(),
            padding(24, 0, 24, 28),
            imePadding(),
            verticalScroll(),
          ]}
          verticalArrangement={{ spacedBy: 16 }}
        >
          {step === "wifi" && network ? (
            <IconButton
              onClick={() => setNetwork(null)}
              colors={{ contentColor: palette.onSurface }}
            >
              <Icon
                source={require("@/assets/icons/arrow_back.xml")}
                size={24}
              />
            </IconButton>
          ) : null}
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
            <WifiStep flow={flow} selected={network} onSelect={setNetwork} />
          ) : null}
          {step === "joining" ? <JoiningStep flow={flow} /> : null}
          {step === "pair" ? <PairStep flow={flow} /> : null}
          {step === "done" && flow.paired ? (
            <DoneStep
              name={flow.paired.name}
              onView={() => {
                const id = flow.paired?.id;
                // onViewScreen closes the route itself: closing it here
                // as well popped twice ("POP … not handled").
                close(() => {
                  if (id) onViewScreen(id);
                  else onClose();
                });
              }}
              onDone={() => close()}
            />
          ) : null}
        </Column>
      </ModalBottomSheet>
    </Host>
  );
}

type Pairing = AddScreenViewProps["pairing"];
type Ble = AddScreenViewProps["ble"];

/**
 * Screens close by, over Bluetooth, nearest first. The TV says "Bring your
 * phone close". The sheet scans as it opens, so it needs no button for the
 * system's device dialog as well.
 */
function FindStep({ ble, onOtherWay }: { ble: Ble; onOtherWay: () => void }) {
  if (ble.blocked) {
    return (
      <>
        <Heading
          icon={require("@/assets/icons/bluetooth.xml")}
          shape="cookie"
          title="Turn on Bluetooth"
          body="NEXIQ finds screens near you over Bluetooth. Turn it on, or allow NEXIQ Nearby devices in Settings."
        />
        <M3Button
          title="Open settings"
          onPress={() => void Linking.openSettings()}
        />
        <M3Button
          title="Try again"
          variant="outlined"
          onPress={() => void ble.find()}
        />
        <ErrorLine message={ble.error} />
        <Options items={[{ label: "Set up another way", meta: "Join the screen's own setup network", icon: require("@/assets/icons/wifi.xml"), onPress: onOtherWay }]} />
      </>
    );
  }
  const screens = ble.nearby;
  return (
    <>
      <Heading
        icon={require("@/assets/icons/bluetooth_searching.xml")}
        shape="cookie"
        title="Bring your phone close"
        body="Hold your phone near the new screen. It appears here when it's close by."
      />
      {screens.length ? (
        <Column
          modifiers={[fillMaxWidth()]}
          verticalArrangement={{ spacedBy: 2 }}
        >
          {screens.map((screen, index) => (
            <M3Row
              key={screen.id}
              index={index}
              count={screens.length}
              title={screen.name}
              meta="Ready to set up"
              leadingIcon={require("@/assets/icons/monitor.xml")}
              onPress={() => void ble.connect(screen.id)}
            />
          ))}
        </Column>
      ) : (
        <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
          <LoadingIndicator color={palette.primary} />
        </Column>
      )}
      <ErrorLine message={ble.error} />
      <Options items={[{ label: "Set up another way", meta: "Join the screen's own setup network", icon: require("@/assets/icons/wifi.xml"), onPress: onOtherWay }]} />
    </>
  );
}

function ConnectingStep({ ble }: { ble: Ble }) {
  return (
    <>
      <Heading
        icon={require("@/assets/icons/bluetooth.xml")}
        shape="clover"
        title="Connecting…"
        body={
          ble.screen
            ? `Connecting to ${ble.screen.name}. Keep your phone close.`
            : "Keep your phone close to the screen."
        }
      />
      <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
        <LoadingIndicator color={palette.primary} />
      </Column>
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
        icon={require("@/assets/icons/pin.xml")}
        shape="sunny"
        title="Check the code"
        body={`Make sure ${ble.screen?.name || "the screen"} shows this code.`}
      />
      <Text
        style={{
          ...typeScale.displaySmall,
          fontSize: 48,
          textAlign: "center",
          letterSpacing: 12,
        }}
        color={palette.onSurface}
      >
        {ble.code}
      </Text>
      <M3Button
        title="It matches"
        loading={ble.busy}
        onPress={() => void ble.confirm()}
      />
      <M3Button
        title="It doesn't match"
        variant="outlined"
        onPress={() => void ble.reject()}
      />
      <ErrorLine message={ble.error} />
      <Options items={[{ label: "Set up another way", meta: "Join the screen's own setup network", icon: require("@/assets/icons/wifi.xml"), onPress: onOtherWay }]} />
    </>
  );
}

/**
 * The screen's setup network and PIN: filled in when the app was opened from
 * the TV's QR code. Otherwise one thing at a time: pick the screen's network
 * from those in range, then its password, then the PIN, all three shown on
 * the TV. Typing the network stays a choice, for when the list can't help.
 */
function ConnectStep({
  pairing,
  onBluetooth,
}: {
  pairing: Pairing;
  onBluetooth?: () => void;
}) {
  const { link } = pairing;
  const picking = pairing.canJoin && canScan;
  const [typing, setTyping] = useState(!picking);
  const [phase, setPhase] = useState<"network" | "password" | "pin">(
    link.ssid ? (link.psk ? "pin" : "password") : "network",
  );
  if (pairing.busy) {
    return (
      <>
        <Heading
          icon={require("@/assets/icons/wifi.xml")}
          shape="cookie"
          title="Connecting to the screen"
          body={link.ssid ? `Joining ${link.ssid}…` : "Reaching the screen…"}
        />
        <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
          <LoadingIndicator color={palette.primary} />
        </Column>
      </>
    );
  }

  // The other ways from here, as one connected group of rows.
  const footer = (extra: Option[] = []) => (
    <>
      {pairing.unreachable ? (
        <M3Button
          title="Open settings"
          variant="outlined"
          onPress={() => void Linking.openSettings()}
        />
      ) : null}
      <ErrorLine message={pairing.error} />
      <Options
        items={[
          ...extra,
          {
            label: "Already online? Pair with code",
            meta: "For a screen that's on the internet already",
            icon: require("@/assets/icons/tv_signin.xml"),
            onPress: pairing.skipToPair,
          },
          ...(onBluetooth
            ? [{ label: "Set up with Bluetooth", meta: "Find the screen close by", icon: require("@/assets/icons/bluetooth.xml"), onPress: onBluetooth }]
            : []),
        ]}
      />
    </>
  );
  const pin = (
    <>
      <M3Field
        label="PIN"
        keyboard="number"
        initialValue={link.pin}
        onChangeText={(value) => pairing.setLink({ pin: value.trim() })}
        onSubmit={() => void pairing.connect()}
      />
      <M3Button
        title="Connect"
        disabled={link.pin.length !== 6}
        onPress={() => void pairing.connect()}
      />
    </>
  );

  // Can't join from the app, or the person chose to type: every field at once.
  if (!pairing.canJoin || typing) {
    return (
      <>
        <Heading
          icon={require("@/assets/icons/wifi.xml")}
          shape="cookie"
          title="Connect to the screen"
          body={
            pairing.canJoin
              ? "Scan the code on the TV with your camera, or type what it shows."
              : "In Settings › Wi-Fi, join the network the TV shows with its password. Then enter the PIN."
          }
        />
        {pairing.canJoin ? (
          <>
            <M3Field
              label="Network (NEXIQ-XXXX)"
              initialValue={link.ssid}
              onChangeText={(ssid) => pairing.setLink({ ssid: ssid.trim() })}
            />
            <M3Field
              label="Password"
              initialValue={link.psk}
              onChangeText={(psk) => pairing.setLink({ psk: psk.trim().toUpperCase() })}
            />
          </>
        ) : null}
        {pin}
        {footer(
          picking
            ? [{ label: "Pick the screen from a list", meta: "Screens waiting nearby", icon: require("@/assets/icons/wifi.xml"), onPress: () => setTyping(false) }]
            : [],
        )}
      </>
    );
  }

  if (phase === "network") {
    return (
      <>
        <Heading
          icon={require("@/assets/icons/wifi.xml")}
          shape="cookie"
          title="Choose the screen"
          body="Screens waiting to be set up show their network on the TV. Pick the one in front of you."
        />
        <SetupNetworkList
          onPick={(ssid) => {
            pairing.setLink({ ssid, psk: "" });
            setPhase("password");
          }}
        />
        {footer([
          { label: "Type the network instead", meta: "Enter what the TV shows", icon: require("@/assets/icons/text_fields.xml"), onPress: () => setTyping(true) },
        ])}
      </>
    );
  }

  const chosen = (
    <M3Row
      index={0}
      count={1}
      title={link.ssid}
      meta="Tap to choose another screen"
      leadingIcon={require("@/assets/icons/monitor.xml")}
      onPress={() => setPhase("network")}
    />
  );
  if (phase === "password") {
    return (
      <>
        <Heading
          icon={require("@/assets/icons/lock.xml")}
          shape="clover"
          title="Enter its password"
          body={`The TV shows the password for ${link.ssid} under the network name.`}
        />
        {chosen}
        <M3Field
          key="password"
          label="Password"
          initialValue={link.psk}
          onChangeText={(psk) => pairing.setLink({ psk: psk.trim().toUpperCase() })}
          onSubmit={() => link.psk.length >= 8 && setPhase("pin")}
        />
        <M3Button title="Continue" disabled={link.psk.length < 8} onPress={() => setPhase("pin")} />
        {footer()}
      </>
    );
  }
  return (
    <>
      <Heading
        icon={require("@/assets/icons/pin.xml")}
        shape="sunny"
        title="Enter the PIN"
        body="The six digits on the TV, under the password."
      />
      {chosen}
      {pin}
      {footer()}
    </>
  );
}

/** Bars for a signal level, 0 to 4. */
const BARS = [
  require("@/assets/icons/signal_wifi_0_bar.xml"),
  require("@/assets/icons/network_wifi_1_bar.xml"),
  require("@/assets/icons/network_wifi_2_bar.xml"),
  require("@/assets/icons/network_wifi_3_bar.xml"),
  require("@/assets/icons/signal_wifi_4_bar.xml"),
];

/**
 * The screens' setup networks in range, strongest first, looked for again
 * every few seconds while the list shows (a TV that has just started appears
 * on its own).
 */
function SetupNetworkList({ onPick }: { onPick: (ssid: string) => void }) {
  const [networks, setNetworks] = useState<SetupNetwork[]>([]);
  const [allowed, setAllowed] = useState<boolean | null>(null);
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const look = async () => {
      try {
        const found = await scanSetupNetworks();
        if (live) setNetworks(found);
      } catch {
        // A scan that fails keeps the last list; the next one may work.
      }
      if (live) timer = setTimeout(() => void look(), 4000);
    };
    void allowScanning().then((ok) => {
      if (!live) return;
      setAllowed(ok);
      if (ok) void look();
    });
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, []);

  if (allowed === false) {
    return (
      <>
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          To list the screens near you, allow NEXIQ to find nearby devices.
        </Text>
        <M3Button title="Open settings" variant="outlined" onPress={() => void Linking.openSettings()} />
      </>
    );
  }
  if (!networks.length) {
    return (
      <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center" verticalArrangement={{ spacedBy: 8 }}>
        <LoadingIndicator color={palette.primary} />
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          Looking for screens…
        </Text>
      </Column>
    );
  }
  return (
    <Column modifiers={[fillMaxWidth()]} verticalArrangement={{ spacedBy: 2 }}>
      {networks.map((network, index) => (
        <M3Row
          key={network.ssid}
          index={index}
          count={networks.length}
          title={network.ssid}
          meta="Waiting to be set up"
          leadingIcon={BARS[Math.max(0, Math.min(4, network.level))]}
          onPress={() => onPick(network.ssid)}
        />
      ))}
    </Column>
  );
}

function WifiStep({
  flow,
  selected,
  onSelect,
}: {
  flow: SetupFlow;
  selected: WifiNetwork | null;
  onSelect: (network: WifiNetwork | null) => void;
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
      <Options
        items={[
          {
            label: "Already online? Pair with code",
            meta: "For a screen that's on the internet already",
            icon: require("@/assets/icons/tv_signin.xml"),
            onPress: flow.skipToPair,
          },
        ]}
      />
    </>
  );
}

function JoiningStep({ flow }: { flow: SetupFlow }) {
  return (
    <>
      <Heading
        icon={require("@/assets/icons/sensors.xml")}
        shape="clover"
        title="Connecting…"
        body={
          flow.mode === "ble"
            ? "The screen is joining your network and adding itself to your fleet. This can take a minute."
            : "The screen is joining your network and adding itself to your fleet. This can take a minute; your phone goes back to its own network meanwhile."
        }
      />
      <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
        <LoadingIndicator color={palette.primary} />
      </Column>
      <Link label="Cancel" onPress={flow.backToWifi} />
    </>
  );
}

function PairStep({ flow }: { flow: SetupFlow }) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");

  return (
    <>
      <Heading
        icon={require("@/assets/icons/tv_signin.xml")}
        shape="clover"
        title="Pair your screen"
        body="Enter the 8-character code the screen shows, such as 7KQ4-M2XP."
      />
      <M3CodeField length={PAIRING_CODE_LENGTH} onChangeText={setCode} />
      <M3Field
        label="Name (optional), e.g. Lobby Menu"
        onChangeText={setName}
      />
      <M3Button
        title="Pair screen"
        loading={flow.busy}
        disabled={code.length !== PAIRING_CODE_LENGTH}
        onPress={() => void flow.pair(code, name)}
      />
      <ErrorLine message={flow.error} />
      <Link label="Back to Wi-Fi" onPress={flow.backToWifi} />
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
      <Heading
        icon={require("@/assets/icons/check_circle.xml")}
        shape="burst"
        title={`${name} is ready`}
        body="It's in your fleet and will start playing its content."
      />
      <M3Button title="View screen" onPress={onView} />
      <M3Button title="Done" variant="outlined" onPress={onDone} />
    </>
  );
}

/** The step's Expressive shape over a centred title and line. */
function Heading({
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
interface Option {
  label: string;
  meta?: string;
  icon: number;
  onPress: () => void;
}

/**
 * The other ways from a step, as a connected group of rows with an icon and
 * a chevron, the way Material lists its choices, instead of text buttons.
 */
function Options({ items }: { items: Option[] }) {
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

function Link({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Column modifiers={[fillMaxWidth()]} horizontalAlignment="center">
      <TextButton onClick={onPress} colors={{ contentColor: palette.primary }}>
        <Text style={typeScale.labelLarge}>{label}</Text>
      </TextButton>
    </Column>
  );
}

function ErrorLine({ message }: { message: string }) {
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
function wifiIcon(signal: number): number {
  if (signal >= 75) return require("@/assets/icons/signal_wifi_4_bar.xml");
  if (signal >= 55) return require("@/assets/icons/network_wifi_3_bar.xml");
  if (signal >= 35) return require("@/assets/icons/network_wifi_2_bar.xml");
  if (signal >= 15) return require("@/assets/icons/network_wifi_1_bar.xml");
  return require("@/assets/icons/signal_wifi_0_bar.xml");
}
