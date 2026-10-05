import { useRef, useState } from "react";
import { relativeTime } from "@/lib/relative-time";
import { ActivityIndicator, Alert } from "react-native";
import { Stack } from "expo-router";
import {
  Button,
  ContentUnavailableView,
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
  frame,
  padding,
  shapes,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { palette } from "@/theme/material";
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
  StatusPill,
} from "./surfaces";
import { M3Skeleton } from "@/components/m3";
import { FILL } from "./shared";

/** Online keeps a fixed green, never the accent; see AGENTS.md. */
const ONLINE = "#34c759";

/**
 * A screen's detail for iOS: a dark hero card with its uptime and state, stat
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
  onOpenLayout,
}: DeviceDetailViewProps) {
  const [remoteOpen, setRemoteOpen] = useState(false);
  const [remoteNote, setRemoteNote] = useState("");
  const noteTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const openRemote = (open: boolean) => {
    setRemoteOpen(open);
    onRemoteOpen(open);
  };

  async function remote(action: RemoteAction) {
    const result = await onRemote(action);
    if (result !== "queued") return;
    setRemoteNote("The screen is offline. This waits until it is back.");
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
          note={remoteNote}
          via={remoteVia}
          onPress={(action) => void remote(action)}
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
      <Card tone="hero" spacing={14}>
        <CardRow>
          <VStack alignment="leading" spacing={2}>
            <CardCaption>
              {device.online ? "Up for" : "Last uptime"}
            </CardCaption>
            <BigValue value={formatUptime(health.uptimeSec)} size={46} />
          </VStack>
          <Spacer />
          <IconBubble
            systemName={device.online ? "bolt.fill" : "bolt.slash"}
            emphasis={device.online}
            size={48}
            tone="hero"
          />
        </CardRow>
        <CardRow>
          <StatusPill
            tone="hero"
            color={device.online ? ONLINE : palette.primary}
            label={device.online ? "Online" : "Offline"}
          />
          <Spacer />
          <CardCaption>{device.model || "NEXIQ Player"}</CardCaption>
        </CardRow>
        <CardCaption>{`Last seen ${lastSeen}`}</CardCaption>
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
          <Card>
            <CardRow>
              <IconBubble systemName="network" size={40} />
              <VStack alignment="leading" spacing={2}>
                <CardCaption>LAN address</CardCaption>
                <Text
                  modifiers={[
                    font({ textStyle: "headline", design: "monospaced" }),
                  ]}
                >
                  {health.address ?? "—"}
                </Text>
              </VStack>
              <Spacer />
            </CardRow>
          </Card>
        </>
      ) : null}

      {software ? (
        <SoftwareCard
          software={software}
          onOpen={onOpenUpdate}
        />
      ) : null}

      <Card onPress={() => openRemote(true)}>
        <CardRow>
          <IconBubble systemName="keyboard" size={40} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>Remote</CardTitle>
            <CardCaption>Arrows, home, and settings</CardCaption>
          </VStack>
          <Spacer />
        </CardRow>
      </Card>

      <CardHeading title="Content" />
      <AssignCard
        icon="rectangle.split.2x1"
        label="Layout"
        value={layout?.label ?? "Not set"}
        options={layoutOptions}
        selected={device.layout_id ?? null}
        onSelect={(id) => void onAssign({ layout_id: id })}
        emptyNote="No layouts yet — create one from Layouts."
      />
      <AssignCard
        icon="play.rectangle.on.rectangle"
        label="Playlist"
        value={playlist?.label ?? "Not set"}
        options={playlistOptions}
        selected={device.playlist_id ?? null}
        onSelect={(id) => void onAssign({ playlist_id: id })}
        emptyNote="Playlists are created in the cloud console."
      />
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

/**
 * The screen's software: what it runs and what's new, the steps of an update
 * while one runs, and how the last one ended. Installing is on the update
 * sheet, which says what's new and what will happen first.
 */
/** The screen's software; tapping it opens Software Update, with its history. */
function SoftwareCard({ software, onOpen }: { software: UpdateSummary; onOpen: () => void }) {
  const failed = software.outcome?.tone === "error";
  return (
    <Card onPress={onOpen}>
      <CardRow>
        <IconBubble
          systemName="arrow.down.circle"
          emphasis={software.available || !!software.steps}
          size={40}
        />
        <VStack alignment="leading" spacing={2}>
          <CardCaption>Software</CardCaption>
          <CardTitle>{software.title}</CardTitle>
          <CardCaption>{software.caption}</CardCaption>
        </VStack>
        <Spacer />
      </CardRow>
      {software.steps ? (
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
      {software.outcome ? (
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
      {software.teaser && !software.outcome ? (
        <Text modifiers={[foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
          {`New: ${software.teaser}`}
        </Text>
      ) : null}
      {software.available ? (
        <Button
          label={failed ? "Try Again" : "See What’s New"}
          onPress={onOpen}
          modifiers={[buttonStyle("glassProminent"), controlSize("large"), frame({ maxWidth: FILL })]}
        />
      ) : null}
    </Card>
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
  // Only "None" means there is nothing to assign yet.
  const empty = options.every((option) => option.id === null);
  return (
    <Card>
      <CardRow>
        <IconBubble systemName={icon} size={40} />
        <VStack alignment="leading" spacing={2}>
          <CardCaption>{label}</CardCaption>
          <CardTitle>{value}</CardTitle>
        </VStack>
        <Spacer />
        <Menu
          label={
            <HStack
              spacing={4}
              modifiers={[
                padding({ horizontal: 12, vertical: 7 }),
                // Built from the text colours, so the pill always inverts its
                // card: dark on light cards, light on dark ones.
                foregroundStyle(palette.surfaceContainer),
                background(palette.onSurface, shapes.capsule()),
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
              onPress={() => onSelect(option.id)}
            />
          ))}
        </Menu>
      </CardRow>
      {empty ? <CardCaption>{emptyNote}</CardCaption> : null}
    </Card>
  );
}
