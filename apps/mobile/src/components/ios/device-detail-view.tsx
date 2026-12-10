import { useEffect, useRef, useState } from "react";
import { relativeTime } from "@/lib/relative-time";
import { ActivityIndicator, Alert, useWindowDimensions } from "react-native";
import { Stack } from "expo-router";
import {
  Button,
  ContentUnavailableView,
  Divider,
  HStack,
  Image,
  Menu,
  ProgressView,
  Spacer,
  Text,
  VStack,
} from "@expo/ui/swift-ui";
import {
  background,
  buttonStyle,
  controlSize,
  font,
  foregroundStyle,
  glassEffect,
  lineLimit,
  minimumScaleFactor,
  frame,
  padding,
  shapes,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { usePalette } from "@/theme/use-palette";
import type { RemoteAction } from "@/lib/api";
import { RemoteSheet } from "./remote-sheet";
import type {
  AssignOption,
  DeviceDetailViewProps,
} from "../device-detail-types";
import {
  describeUpdate,
  deviceHealth,
  formatStorage,
  formatUptime,
  type UpdateSummary,
} from "../device-format";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardPage,
  CardPair,
  CardRow,
  CardTitle,
  IconBubble,
  headlineTint,
  StatusPill,
} from "./surfaces";
import { M3Skeleton } from "@/components/m3";
import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { haptic } from "@/lib/haptics";
import { FILL } from "./shared";

/** Online keeps a fixed green, never the accent; see AGENTS.md. */
const ONLINE = "#34c759";

/**
 * A screen's detail for iOS: a glass summary with its uptime and state, stat
 * tiles for storage and Wi-Fi, and cards for what it plays, each with a native
 * pull-down to change it. Rename and Reboot live in the navigation bar's `⋯`
 * menu, confirmed by system alerts — the way iOS keeps rare and destructive
 * actions out of the content.
 */
export function DeviceDetailView({
  loading,
  device,
  error,
  onRetry,
  onDismissError,
  refreshing,
  onRefresh,
  busy,
  layoutOptions,
  playlistOptions,
  outputOptions,
  outputControls,
  onAssignOutput,
  onRename,
  onAssign,
  onReboot,
  onRemote,
  onRemoteOpen,
  remoteVia,
  onChangeWifi,
  update,
  lastUpdate,
  onOpenUpdate,
  onHomePreferences,
  onSystemSettings,
  onOpenLayout,
}: DeviceDetailViewProps) {
  const palette = usePalette();
  const { fontScale } = useWindowDimensions();
  const SummaryRow = fontScale > 1.3 ? VStack : CardRow;
  const [remoteOpen, setRemoteOpen] = useState(false);
  const [remoteOutput, setRemoteOutput] = useState<string>();
  const [remoteNote, setRemoteNote] = useState("");
  const noteTimer = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );

  useEffect(() => () => { if (noteTimer.current) clearTimeout(noteTimer.current); }, []);

  const openRemote = (open: boolean, output?: string) => {
    if (open) setRemoteOutput(output);
    setRemoteOpen(open);
    // Bluetooth carries the screen's own keys; an HDMI output's go through the cloud.
    onRemoteOpen(open && !output);
  };

  async function remote(action: RemoteAction, output?: string) {
    const result = await onRemote(action, output);
    setRemoteNote(
      result === "completed"
        ? "Completed by the screen."
        : result === "sent"
          ? "Delivered to the screen."
          : result === "queued"
            ? "The screen is offline. This waits until it is back."
            : "Not delivered. Try again while connected.",
    );
    if (noteTimer.current) clearTimeout(noteTimer.current);
    noteTimer.current = setTimeout(() => setRemoteNote(""), 2500);
  }

  if (loading) {
    return (
      <CardPage title="Screen">
        <M3Skeleton variant="cards" />
      </CardPage>
    );
  }

  if (!device) {
    return (
      <CardPage title="Screen">
        <ContentUnavailableView
          title={error ? "Can’t Reach This Screen" : "Screen Not Found"}
          systemImage={error ? "wifi.exclamationmark" : "tv.slash"}
          description={
            error
              ? "The fleet service didn’t answer. Check the connection and try again."
              : "It may have been removed from this organisation."
          }
        />
        <Button
          label="Try Again"
          onPress={onRetry}
          modifiers={[
            buttonStyle("glass"),
            controlSize("large"),
            frame({ maxWidth: FILL }),
          ]}
        />
      </CardPage>
    );
  }

  const tel = device.telemetry ?? {};
  const hasTelemetry = Object.keys(tel).length > 0;
  const health = deviceHealth(tel);
  const name = device.name || device.id;
  const lastSeen = device.last_seen ? relativeTime(device.last_seen) : "—";
  const layout = layoutOptions.find(
    (option) => option.id === (device.layout_id ?? null),
  );
  const playlist = playlistOptions.find(
    (option) => option.id === (device.playlist_id ?? null),
  );
  const software = describeUpdate(update, device.online, lastUpdate);
  // Every HDMI output the screen reports or has an assignment for, with what
  // can be done to it from here.
  const identifiable = device.online && device.capabilities.includes("identify.output") ? health.activeHDMI : [];
  const outputs = [...new Set([...outputControls.map(({ port }) => port), ...identifiable])].map((port) => {
    const control = outputControls.find((item) => item.port === port);
    return { port, control, remote: !!control?.remote, identify: identifiable.includes(port) };
  });

  const rename = () =>
    Alert.prompt(
      "Rename Screen",
      "Shown in the fleet and on the player.",
      [
        { text: "Cancel", style: "cancel" },
        {
          text: "Save",
          onPress: (next?: string) => void onRename((next ?? "").trim()),
        },
      ],
      "plain-text",
      device.name ?? "",
    );

  const reboot = () =>
    Alert.alert(
      `Reboot ${name}?`,
      "It will restart and reconnect when ready.",
      [
        { text: "Cancel", style: "cancel" },
        {
          text: "Reboot",
          style: "destructive",
          onPress: () =>
            void onReboot().then((sent) => {
              if (sent)
                Alert.alert("Reboot Sent", "The cloud accepted the command.");
            }),
        },
      ],
    );

  return (
    <CardPage
      title={name}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{
        message: error,
        actionLabel: "Retry",
        onAction: onRetry,
        onDismiss: onDismissError,
      }}
      sheet={
        <RemoteSheet
          visible={remoteOpen}
          output={remoteOutput}
          note={remoteNote}
          via={remoteOutput ? "internet" : remoteVia}
          onPress={(action) => void remote(action, remoteOutput)}
          onDismiss={() => openRemote(false)}
        />
      }
      toolbar={
        <Stack.Toolbar placement="right">
          {busy ? (
            <Stack.Toolbar.View hidesSharedBackground>
              <ActivityIndicator />
            </Stack.Toolbar.View>
          ) : null}
          <Stack.Toolbar.Menu
            icon="ellipsis"
            accessibilityLabel="Screen actions"
          >
            <Stack.Toolbar.MenuAction icon="pencil" onPress={rename}>
              Rename
            </Stack.Toolbar.MenuAction>
            <Stack.Toolbar.MenuAction
              icon="rectangle.split.2x1"
              onPress={onOpenLayout}
            >
              {device.layout_id ? "Edit Zone Content" : "Browse Layouts"}
            </Stack.Toolbar.MenuAction>
            {onChangeWifi ? (
              <Stack.Toolbar.MenuAction icon="wifi" onPress={onChangeWifi}>
                Change Wi-Fi
              </Stack.Toolbar.MenuAction>
            ) : null}
            <Stack.Toolbar.MenuAction icon="power" destructive onPress={reboot}>
              Reboot
            </Stack.Toolbar.MenuAction>
          </Stack.Toolbar.Menu>
        </Stack.Toolbar>
      }
    >
      <Card tone="glass" glassTint={headlineTint(palette.primary)} spacing={12}>
        <CardRow>
          <VStack alignment="leading" spacing={2}>
            <CardCaption>
              {device.online ? "Up for" : "Last uptime"}
            </CardCaption>
            <BigValue value={formatUptime(health.uptimeSec)} size={44} />
          </VStack>
          <Spacer />
          <IconBubble
            systemName={device.online ? "bolt.fill" : "bolt.slash"}
            emphasis={device.online}
            size={44}
          />
        </CardRow>
        <SummaryRow>
          <StatusPill
            color={device.online ? ONLINE : palette.primary}
            label={device.online ? "Online" : "Offline"}
          />
          {fontScale <= 1.3 ? <Spacer /> : null}
          <CardCaption>{device.model || "NEXIQ Player"}</CardCaption>
        </SummaryRow>
        <CardCaption>{`Last seen ${lastSeen}`}</CardCaption>
      </Card>

      {/* Cards that belong together are one card in parts, a hairline apart. */}
      <Card spacing={0} inset={12}>
        <LinkRow
          icon="keyboard"
          title="Remote"
          caption="Arrows, home, and settings"
          onPress={() => openRemote(true)}
        />
        {onChangeWifi ? (
          <>
            <Divider modifiers={[padding({ vertical: 8 })]} />
            <LinkRow
              icon="wifi"
              title="Wi-Fi"
              caption={health.ssid ? `On ${health.ssid} · Change` : "Change the network"}
              onPress={onChangeWifi}
            />
          </>
        ) : null}
      </Card>

      {hasTelemetry ? (
        <>
          <CardPair>
            <StatCard
              icon="internaldrive"
              label="Storage"
              value={formatStorage(health.freeMB).split(" ")[0]}
              unit={`${formatStorage(health.freeMB).split(" ")[1] ?? ""} free`}
            />
            <StatCard
              icon="wifi"
              label="Wi-Fi"
              value={health.signal.value}
              unit={health.signal.unit}
              caption={
                health.signal.value === "—" && health.ssid
                  ? health.ssid
                  : health.signal.caption
              }
            />
          </CardPair>
        </>
      ) : null}

      {/* The LAN address and the software, connected; Software Update is always reachable. */}
      <Card spacing={0} inset={12}>
        {hasTelemetry ? (
          <>
            <CardRow>
              <IconBubble systemName="network" size={40} />
              <VStack alignment="leading" spacing={2}>
                <CardCaption>LAN address</CardCaption>
                <Text
                  modifiers={[
                    font({ textStyle: "headline", design: "monospaced" }),
                    lineLimit(1), minimumScaleFactor(0.6),
                  ]}
                >
                  {health.address ?? "—"}
                </Text>
              </VStack>
              <Spacer />
            </CardRow>
            <Divider modifiers={[padding({ vertical: 8 })]} />
          </>
        ) : null}
        <SoftwareCard software={software} onOpen={onOpenUpdate} />
      </Card>

      {outputs.length > 0 ? (
        <>
          <CardHeading title="HDMI Outputs" count={outputs.length} />
          <Card spacing={0} inset={12}>
            {outputs.map((output, index) => (
              <VStack key={output.port} alignment="leading" spacing={8}>
                {index > 0 ? <Divider modifiers={[padding({ vertical: 8 })]} /> : null}
                {onAssignOutput && output.control ? (
                  <AssignCard
                    icon="display"
                    label={output.port}
                    value={output.control.label}
                    options={outputOptions}
                    selected={output.control.selected}
                    onSelect={(id) => { if (!busy) void onAssignOutput(output.port, id); }}
                    emptyNote="Publish a playlist or layout before assigning it."
                  />
                ) : (
                  <CardRow>
                    <IconBubble systemName="display" size={40} />
                    <VStack alignment="leading" spacing={2}>
                      <CardCaption>{output.port}</CardCaption>
                      <CardTitle>{output.control?.label ?? "Connected"}</CardTitle>
                    </VStack>
                    <Spacer />
                  </CardRow>
                )}
                {output.remote || output.identify ? (
                  <HStack spacing={8}>
                    {output.remote ? (
                      <Button
                        label="Remote"
                        systemImage="keyboard"
                        onPress={() => openRemote(true, output.port)}
                        modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL })]}
                      />
                    ) : null}
                    {output.identify ? (
                      <Button
                        label="Identify"
                        systemImage="eye"
                        onPress={() => void remote("identify", output.port)}
                        modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL })]}
                      />
                    ) : null}
                  </HStack>
                ) : null}
              </VStack>
            ))}
            {!remoteOpen && remoteNote ? (
              <VStack alignment="leading" modifiers={[padding({ top: 8 })]}>
                <CardCaption>{remoteNote}</CardCaption>
              </VStack>
            ) : null}
          </Card>
        </>
      ) : null}

      {onSystemSettings || onHomePreferences ? (
        <>
          <CardHeading title="System" />
          <Card spacing={0} inset={12}>
            {onSystemSettings ? (
              <LinkRow
                icon="tv"
                title="Display & Recovery"
                caption="Display mode, outputs, management and recovery"
                onPress={onSystemSettings}
              />
            ) : null}
            {onSystemSettings && onHomePreferences ? <Divider modifiers={[padding({ vertical: 8 })]} /> : null}
            {onHomePreferences ? (
              <LinkRow
                icon="square.grid.2x2"
                title="Home Preferences"
                caption="What the TV's Home shows, and in which order"
                onPress={onHomePreferences}
              />
            ) : null}
          </Card>
        </>
      ) : null}

      <CardHeading title="Content" />
      <Card spacing={0} inset={12}>
        <AssignCard
          icon="rectangle.split.2x1"
          label="Layout"
          value={layout?.label ?? "Not set"}
          options={layoutOptions}
          selected={device.layout_id ?? null}
          onSelect={(id) => void onAssign({ layout_id: id })}
          emptyNote="No layouts yet — create one from Layouts."
        />
        <Divider modifiers={[padding({ vertical: 8 })]} />
        <AssignCard
          icon="play.rectangle.on.rectangle"
          label="Playlist"
          value={playlist?.label ?? "Not set"}
          options={playlistOptions}
          selected={device.playlist_id ?? null}
          onSelect={(id) => void onAssign({ playlist_id: id })}
          emptyNote="Playlists are created in the cloud console."
        />
      </Card>
    </CardPage>
  );
}

function StatCard({
  icon,
  label,
  value,
  unit,
  caption,
}: {
  icon: SFSymbol;
  label: string;
  value: string;
  unit?: string;
  caption?: string;
}) {
  return (
    <Card spacing={10}>
      <CardRow>
        <IconBubble systemName={icon} size={36} />
        <Spacer />
      </CardRow>
      <VStack alignment="leading" spacing={0}>
        <BigValue value={value} unit={unit} size={34} />
        <CardCaption>{caption ?? label}</CardCaption>
      </VStack>
    </Card>
  );
}

/** A row of a connected card that opens another page. */
function LinkRow({
  icon,
  title,
  caption,
  onPress,
}: {
  icon: SFSymbol;
  title: string;
  caption: string;
  onPress: () => void;
}) {
  return (
    <Button onPress={onPress} modifiers={[buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 })]}>
      <CardRow interactive>
        <IconBubble systemName={icon} size={36} />
        <VStack alignment="leading" spacing={2}>
          <CardTitle>{title}</CardTitle>
          <CardCaption>{caption}</CardCaption>
        </VStack>
        <Spacer />
        <Image systemName="chevron.right" modifiers={[font({ size: 14, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]} />
      </CardRow>
    </Button>
  );
}

/**
 * The screen's software, a part of a connected card: what it runs and what's
 * new, the steps of an update while one runs, and how the last one ended.
 * Tapping it opens Software Update, with installing, phone delivery and history.
 */
function SoftwareCard({ software, onOpen }: { software: UpdateSummary | null; onOpen: () => void }) {
  const palette = usePalette();
  const failed = software?.outcome?.tone === "error";
  return (
    <VStack alignment="leading" spacing={10}>
      <Button onPress={onOpen} modifiers={[buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 })]}>
        <CardRow interactive>
          <IconBubble
            systemName="arrow.down.circle"
            emphasis={!!software?.available || !!software?.steps}
            size={40}
          />
          <VStack alignment="leading" spacing={2}>
            <CardCaption>Software Update</CardCaption>
            <CardTitle>{software?.title ?? "Check software"}</CardTitle>
            <CardCaption>{software?.caption ?? "Versions, downloads and update history"}</CardCaption>
          </VStack>
          <Spacer />
          <Image systemName="chevron.right" modifiers={[font({ size: 14, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]} />
        </CardRow>
      </Button>
      {software?.steps ? (
        <VStack alignment="leading" spacing={10}>
          {software.steps.map((step) => (
            <VStack key={step.label} alignment="leading" spacing={6}>
              <HStack spacing={10}>
                <Image
                  systemName={
                    step.state === "done"
                      ? "checkmark.circle.fill"
                      : step.state === "active"
                        ? "circle.dotted.circle"
                        : "circle"
                  }
                  modifiers={[
                    font({ size: 18 }),
                    foregroundStyle(
                      step.state === "todo"
                        ? { type: "hierarchical", style: "tertiary" }
                        : { type: "color", color: palette.primary },
                    ),
                  ]}
                />
                <Text
                  modifiers={[
                    font({ weight: step.state === "active" ? "semibold" : "regular" }),
                    ...(step.state === "todo"
                      ? [foregroundStyle({ type: "hierarchical", style: "secondary" })]
                      : []),
                  ]}
                >
                  {step.progress != null
                    ? `${step.label} · ${Math.round(step.progress * 100)}%`
                    : step.label}
                </Text>
                <Spacer />
              </HStack>
              {step.progress != null ? <ProgressView value={step.progress} /> : null}
            </VStack>
          ))}
        </VStack>
      ) : null}
      {software?.outcome ? (
        <HStack alignment="top" spacing={10}>
          <Image
            systemName={failed ? "exclamationmark.circle.fill" : "checkmark.circle.fill"}
            modifiers={[
              font({ size: 18 }),
              foregroundStyle({ type: "color", color: failed ? palette.error : ONLINE }),
            ]}
          />
          <VStack alignment="leading" spacing={2}>
            <Text modifiers={[font({ weight: "semibold" })]}>{software.outcome.title}</Text>
            {software.outcome.body ? (
              <Text modifiers={[foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
                {software.outcome.body}
              </Text>
            ) : null}
            {software.outcome.detail ? (
              <Text
                modifiers={[
                  font({ textStyle: "footnote", design: "monospaced" }),
                  foregroundStyle({ type: "hierarchical", style: "secondary" }),
                ]}
              >
                {software.outcome.detail}
              </Text>
            ) : null}
          </VStack>
          <Spacer />
        </HStack>
      ) : null}
      {software?.teaser && !software.outcome ? (
        <Text modifiers={[foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
          {`New: ${software.teaser}`}
        </Text>
      ) : null}
      {software?.available ? (
        <Button
          label={failed ? "Try Again" : "See What’s New"}
          onPress={onOpen}
          modifiers={[buttonStyle("glassProminent"), controlSize("large"), frame({ maxWidth: FILL })]}
        />
      ) : null}
    </VStack>
  );
}

/**
 * What a screen plays, with a pull-down to change it: the choices open as a
 * native menu from the pill, with a checkmark on the current one.
 */
function AssignCard({
  icon,
  label,
  value,
  options,
  selected,
  onSelect,
  emptyNote,
}: {
  icon: SFSymbol;
  label: string;
  value: string;
  options: AssignOption[];
  selected: string | null;
  onSelect: (id: string | null) => void;
  emptyNote: string;
}) {
  const palette = usePalette();
  // Only "None" means there is nothing to assign yet.
  const { reducedTransparency } = useAccessibilityPreferences();
  const { fontScale } = useWindowDimensions();
  const AssignmentRow = fontScale > 1.3 ? VStack : CardRow;
  const empty = options.every((option) => option.id === null);
  return (
    <VStack alignment="leading" spacing={8}>
      <AssignmentRow>
        <IconBubble systemName={icon} size={40} />
        <VStack alignment="leading" spacing={2}>
          <CardCaption>{label}</CardCaption>
          <CardTitle>{value}</CardTitle>
        </VStack>
        {fontScale <= 1.3 ? <Spacer /> : null}
        <Menu
          label={
            <HStack
              spacing={4}
              modifiers={[
                padding({ horizontal: 12, vertical: 10 }),
                frame({ minHeight: 44 }),
                foregroundStyle(palette.primary),
                reducedTransparency ? background(palette.surfaceContainerHigh, shapes.capsule()) : glassEffect({ glass: { variant: "regular", interactive: true }, shape: "capsule" }),
              ]}
            >
              <Text
                modifiers={[
                  font({ textStyle: "subheadline", weight: "semibold" }),
                ]}
              >
                Change
              </Text>
              <Image
                systemName="chevron.down"
                modifiers={[font({ textStyle: "caption2", weight: "bold" })]}
              />
            </HStack>
          }
        >
          {options.map((option) => (
            <Button
              key={option.id ?? "none"}
              label={option.label}
              systemImage={option.id === selected ? "checkmark" : undefined}
              onPress={() => { if (option.id !== selected) { haptic("selection"); onSelect(option.id); } }}
            />
          ))}
        </Menu>
      </AssignmentRow>
      {empty ? <CardCaption>{emptyNote}</CardCaption> : null}
    </VStack>
  );
}
