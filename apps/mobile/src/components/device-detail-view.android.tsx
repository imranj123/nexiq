import { useRef, useState } from "react";
import { relativeTime } from "@/lib/relative-time";
import { Box, Column, Icon, ModalBottomSheet, Row, Text, type ModalBottomSheetRef } from "@expo/ui/jetpack-compose";
import {
  background,
  clickable,
  clip,
  fillMaxWidth,
  padding,
  rotate,
  Shapes,
  size,
} from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { palette } from "@/theme/material";
import {
  M3Button,
  M3Dialog,
  M3Empty,
  M3Fab,
  M3Meter,
  M3Picker,
  M3PromptDialog,
  M3Screen,
  M3Skeleton,
} from "@/components/m3";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardPair,
  CardRow,
  CardTitle,
  Gap,
  Grow,
  IconBlob,
  StatusPill,
  stateColors,
  type BlobShape,
} from "@/components/m3/cards.android";
import type { RemoteAction } from "@/lib/api";
import { viaLabel, type LinkVia } from "@/lib/use-screen-link";
import type {
  AssignOption,
  DeviceDetailViewProps,
} from "./device-detail-types";
import { SheetHandle } from "@/components/m3/sheet-handle.android";
import {
  describeUpdate,
  deviceHealth,
  formatStorage,
  formatUptime,
  type UpdateSummary,
} from "./device-format";

/**
 * A screen's detail for Android, in the card language drawn in Material 3
 * Expressive: the headline card with its uptime and state, stat cards for
 * storage and Wi-Fi, and cards for what it plays, each opening a picker
 * sheet. Reboot stays the error-toned FAB with its confirmation; rename is a
 * card that opens a dialog. iOS draws the same layout in Liquid Glass
 * (`ios/device-detail-view.tsx`).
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
  onBack,
}: DeviceDetailViewProps) {
  const [picking, setPicking] = useState<"layout" | "playlist" | null>(null);
  const [renaming, setRenaming] = useState(false);
  const [confirmingReboot, setConfirmingReboot] = useState(false);
  const [rebootSent, setRebootSent] = useState(false);
  const [remoteOpen, setRemoteOpen] = useState(false);
  const [remoteNote, setRemoteNote] = useState("");
  const noteTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const openRemote = (open: boolean) => {
    setRemoteOpen(open);
    onRemoteOpen(open);
  };

  async function remote(action: Parameters<typeof onRemote>[0]) {
    const result = await onRemote(action);
    if (result !== "queued") return;
    setRemoteNote("The screen is offline. This waits until it is back.");
    if (noteTimer.current) clearTimeout(noteTimer.current);
    noteTimer.current = setTimeout(() => setRemoteNote(""), 2500);
  }

  if (loading) {
    return (
      <M3Screen title="Screen" onBack={onBack}>
        <M3Skeleton variant="cards" />
      </M3Screen>
    );
  }

  if (!device) {
    // Nothing to show: the placeholder says so, and what went wrong goes to
    // the snackbar at the bottom with Retry, like every other screen.
    return (
      <M3Screen
        title="Screen"
        onBack={onBack}
        refreshing={refreshing}
        onRefresh={onRefresh}
        snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      >
        <M3Empty
          icon={error ? require("@/assets/icons/wifi_off.xml") : require("@/assets/icons/monitor.xml")}
          title={error ? "Can’t reach this screen" : "Screen not found"}
          body={
            error
              ? "NEXIQ didn’t answer. Check your connection; it tries again on its own."
              : "It may have been removed from this organisation."
          }
        />
      </M3Screen>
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
  const storage = formatStorage(health.freeMB).split(" ");
  const software = describeUpdate(update, device.online, lastUpdate);

  return (
    <M3Screen
      title={name}
      subtitle={device.model || "NEXIQ Player"}
      onBack={onBack}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{
        message: error,
        actionLabel: "Retry",
        onAction: onRetry,
        onDismiss: onDismissError,
      }}
      sheet={
        <>
          <M3Picker
            visible={picking === "layout"}
            title="Assign a layout"
            options={layoutOptions}
            value={device.layout_id ?? null}
            onChange={(id) => void onAssign({ layout_id: id })}
            onDismiss={() => setPicking(null)}
            icon={require("@/assets/icons/dashboard.xml")}
            emptyTitle="No layouts yet"
            emptyBody="Create one from Layouts, then come back to assign it."
          />
          <M3Picker
            visible={picking === "playlist"}
            title="Assign a playlist"
            options={playlistOptions}
            value={device.playlist_id ?? null}
            onChange={(id) => void onAssign({ playlist_id: id })}
            onDismiss={() => setPicking(null)}
            icon={require("@/assets/icons/playlist_add.xml")}
            emptyTitle="No playlists yet"
            emptyBody="Make one from Content: pick media and choose New playlist."
          />
          <RemoteSheet
            open={remoteOpen}
            note={remoteNote}
            via={remoteVia}
            onPress={(action) => void remote(action)}
            onDismiss={() => openRemote(false)}
          />
        </>
      }
      fab={
        <M3Fab
          label="Reboot"
          icon={require("@/assets/icons/restart_alt.xml")}
          tone="error"
          onPress={() => setConfirmingReboot(true)}
        />
      }
      dialog={
        <>
          <M3PromptDialog
            visible={renaming}
            title="Rename screen"
            message="Shown in the fleet and on the player."
            label="Screen name"
            initialValue={device.name ?? ""}
            confirmLabel="Save"
            onConfirm={(next) => {
              setRenaming(false);
              if (next !== device.name) void onRename(next);
            }}
            onDismiss={() => setRenaming(false)}
          />
          <M3Dialog
            visible={confirmingReboot}
            title={`Reboot ${name}?`}
            message="It will restart and reconnect when ready."
            confirmLabel="Reboot"
            destructive
            onConfirm={() => {
              setConfirmingReboot(false);
              void onReboot().then((sent) => setRebootSent(sent));
            }}
            onDismiss={() => setConfirmingReboot(false)}
          />
          <M3Dialog
            visible={rebootSent}
            title="Reboot sent"
            message="The cloud accepted the command."
            confirmLabel="Done"
            hideDismiss
            onConfirm={() => setRebootSent(false)}
            onDismiss={() => setRebootSent(false)}
          />
        </>
      }
    >
      {/* Uptime, the remote and Wi-Fi are one card in parts, connected. */}
      <Card tone="hero" spacing={16} group="top">
        <CardRow>
          <Grow>
            <CardCaption tone="hero">
              {device.online ? "Up for" : "Last uptime"}
            </CardCaption>
            <BigValue
              value={formatUptime(health.uptimeSec)}
              size={46}
              tone="hero"
            />
          </Grow>
          <IconBlob
            icon={require("@/assets/icons/bolt.xml")}
            shape="burst"
            emphasis={device.online}
            size={60}
            tone="hero"
          />
        </CardRow>
        <CardRow>
          <StatusPill
            tone="hero"
            color={device.online ? stateColors().online : palette.error}
            label={device.online ? "Online" : "Offline"}
          />
        </CardRow>
        <CardCaption tone="hero">{`Last seen ${lastSeen}`}</CardCaption>
      </Card>

      <Card group={onChangeWifi ? "middle" : "bottom"} onPress={() => openRemote(true)}>
        <CardRow>
          <IconBlob icon={require("@/assets/icons/sensors.xml")} shape="cookie" size={44} />
          <Grow>
            <CardTitle>Remote</CardTitle>
            <CardCaption>Arrows, home, and settings</CardCaption>
          </Grow>
        </CardRow>
      </Card>

      {onChangeWifi ? (
        <Card group="bottom" onPress={onChangeWifi}>
          <CardRow>
            <IconBlob icon={require("@/assets/icons/wifi.xml")} shape="sunny" size={44} />
            <Grow>
              <CardTitle>Wi-Fi</CardTitle>
              <CardCaption>{health.ssid ? `On ${health.ssid} · Change` : "Change the network"}</CardCaption>
            </Grow>
          </CardRow>
        </Card>
      ) : null}

      {hasTelemetry ? (
        <>
          <CardPair>
            <StatCard
              icon={require("@/assets/icons/sd_card.xml")}
              shape="clover"
              value={storage[0]}
              unit={storage[1] ? `${storage[1]} free` : undefined}
              caption="Storage"
            />
            <StatCard
              icon={require("@/assets/icons/wifi.xml")}
              shape="sunny"
              value={health.signal.value}
              unit={health.signal.unit}
              caption={
                health.signal.value === "—" && health.ssid
                  ? health.ssid
                  : health.signal.caption
              }
            />
          </CardPair>
          <Card group={software ? "top" : undefined}>
            <CardRow>
              <IconBlob
                icon={require("@/assets/icons/lan.xml")}
                shape="circle"
                size={44}
              />
              <Grow>
                <CardCaption>LAN address</CardCaption>
                <Text
                  style={{ ...typeScale.titleMedium, fontFamily: "monospace" }}
                  color={palette.onSurface}
                >
                  {health.address ?? "—"}
                </Text>
              </Grow>
            </CardRow>
          </Card>
        </>
      ) : null}

      {software ? (
        <SoftwareCard software={software} onOpen={onOpenUpdate} group={hasTelemetry ? "bottom" : undefined} />
      ) : null}

      <CardHeading title="Content" />
      <AssignCard
        group="top"
        icon={require("@/assets/icons/dashboard.xml")}
        label="Layout"
        value={layout?.label ?? "Not set"}
        options={layoutOptions}
        onChange={() => setPicking("layout")}
        emptyNote="No layouts yet — create one from Layouts."
      />
      <AssignCard
        group="bottom"
        icon={require("@/assets/icons/playlist_add.xml")}
        label="Playlist"
        value={playlist?.label ?? "Not set"}
        options={playlistOptions}
        onChange={() => setPicking("playlist")}
        emptyNote="Make a playlist from Content first."
      />

      <CardHeading title="Manage" />
      <CardPair>
        <ActionCard
          icon={require("@/assets/icons/edit.xml")}
          title="Rename"
          caption="Change its name"
          onPress={() => setRenaming(true)}
        />
        <ActionCard
          icon={require("@/assets/icons/dashboard.xml")}
          title={device.layout_id ? "Zones" : "Layouts"}
          caption={device.layout_id ? "Edit zone content" : "Browse layouts"}
          onPress={onOpenLayout}
        />
      </CardPair>
      {/* Clear of the Reboot FAB at the foot of the list. */}
      <Gap size={72} />
    </M3Screen>
  );
}

function StatCard({
  icon,
  shape,
  value,
  unit,
  caption,
}: {
  icon: number;
  shape: BlobShape;
  value: string;
  unit?: string;
  caption: string;
}) {
  return (
    <Card half spacing={10}>
      <IconBlob icon={icon} shape={shape} size={40} />
      <Column verticalArrangement={{ spacedBy: 0 }}>
        <BigValue value={value} unit={unit} size={34} />
        <CardCaption>{caption}</CardCaption>
      </Column>
    </Card>
  );
}

/**
 * The screen's software: what it runs and what's new, the steps of an update
 * while one runs, and how the last one ended. Installing is on the update
 * sheet, which says what's new and what will happen first.
 */
/** The screen's software; tapping it opens Software Update, with its history. */
function SoftwareCard({
  software,
  onOpen,
  group,
}: {
  software: UpdateSummary;
  onOpen: () => void;
  /** Connected under the LAN address, when the screen reports one. */
  group?: "bottom";
}) {
  const tone = software.available ? "tonal" : "surface";
  const failed = software.outcome?.tone === "error";
  return (
    <Card tone={tone} group={group} onPress={onOpen}>
      <CardRow>
        <IconBlob
          icon={require("@/assets/icons/system_update.xml")}
          shape="puffy"
          emphasis={software.available || !!software.steps}
          size={44}
          tone={tone}
        />
        <Grow>
          <CardCaption tone={tone}>Software</CardCaption>
          <CardTitle tone={tone}>{software.title}</CardTitle>
          <CardCaption tone={tone}>{software.caption}</CardCaption>
        </Grow>
        <Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSurfaceVariant} />
      </CardRow>
      {software.steps ? (
        <Column verticalArrangement={{ spacedBy: 10 }}>
          {software.steps.map((step) => (
            <Column key={step.label} verticalArrangement={{ spacedBy: 6 }}>
              <Row verticalAlignment="center" horizontalArrangement={{ spacedBy: 12 }}>
                <Icon
                  source={
                    step.state === "done"
                      ? require("@/assets/icons/check_circle.xml")
                      : step.state === "active"
                        ? require("@/assets/icons/pending.xml")
                        : require("@/assets/icons/radio_button_unchecked.xml")
                  }
                  size={22}
                  tint={step.state === "todo" ? palette.outline : palette.primary}
                />
                <Text
                  style={step.state === "active" ? typeScale.titleMedium : typeScale.bodyMedium}
                  color={step.state === "todo" ? palette.onSurfaceVariant : palette.onSurface}
                >
                  {step.progress != null ? `${step.label} · ${Math.round(step.progress * 100)}%` : step.label}
                </Text>
              </Row>
              {step.progress != null ? <M3Meter label={step.label} pct={step.progress * 100} /> : null}
            </Column>
          ))}
        </Column>
      ) : null}
      {software.outcome ? (
        <Row verticalAlignment="top" horizontalArrangement={{ spacedBy: 12 }}>
          <Icon
            source={failed ? require("@/assets/icons/error.xml") : require("@/assets/icons/check_circle.xml")}
            size={22}
            tint={failed ? palette.error : stateColors().online}
          />
          <Grow>
            <Text style={typeScale.titleMedium} color={failed ? palette.error : palette.onSurface}>
              {software.outcome.title}
            </Text>
            {software.outcome.body ? (
              <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
                {software.outcome.body}
              </Text>
            ) : null}
            {software.outcome.detail ? (
              <Text style={{ ...typeScale.labelMedium, fontFamily: "monospace" }} color={palette.onSurfaceVariant}>
                {software.outcome.detail}
              </Text>
            ) : null}
          </Grow>
        </Row>
      ) : null}
      {software.teaser && !software.outcome ? (
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          {`New: ${software.teaser}`}
        </Text>
      ) : null}
      {software.available ? (
        <M3Button title={failed ? "Try again" : "See what's new"} onPress={onOpen} />
      ) : null}
    </Card>
  );
}

/** What a screen plays, with a tonal "Change" pill that opens the picker. */
function AssignCard({
  icon,
  label,
  value,
  options,
  onChange,
  emptyNote,
  group,
}: {
  icon: number;
  label: string;
  value: string;
  options: AssignOption[];
  onChange: () => void;
  emptyNote: string;
  /** Layout and playlist are connected: what the screen plays. */
  group?: "top" | "bottom";
}) {
  const empty = options.every((option) => option.id === null);
  return (
    <Card group={group} onPress={onChange}>
      <CardRow>
        <IconBlob icon={icon} shape="circle" size={44} />
        <Grow>
          <CardCaption>{label}</CardCaption>
          <CardTitle>{value}</CardTitle>
        </Grow>
        <Row
          modifiers={[
            clip(Shapes.RoundedCorner(100)),
            background(palette.secondaryContainer),
            padding(14, 8, 10, 8),
          ]}
          verticalAlignment="center"
          horizontalArrangement={{ spacedBy: 4 }}
        >
          <Text
            style={typeScale.labelLarge}
            color={palette.onSecondaryContainer}
          >
            Change
          </Text>
          <Icon
            source={require("@/assets/icons/expand_more.xml")}
            size={18}
            tint={palette.onSecondaryContainer}
          />
        </Row>
      </CardRow>
      {empty ? <CardCaption>{emptyNote}</CardCaption> : null}
    </Card>
  );
}

function ActionCard({
  icon,
  title,
  caption,
  onPress,
}: {
  icon: number;
  title: string;
  caption: string;
  onPress: () => void;
}) {
  return (
    <Card half onPress={onPress} spacing={10}>
      <IconBlob icon={icon} shape="cookie" emphasis size={40} />
      <Column verticalArrangement={{ spacedBy: 2 }}>
        <CardTitle>{title}</CardTitle>
        <CardCaption lines={1}>{caption}</CardCaption>
      </Column>
    </Card>
  );
}

const PAD = 72;

/** The on-screen remote: the same keys as a keyboard plugged into the display. */
function RemoteSheet({
  open,
  note,
  via,
  onPress,
  onDismiss,
}: {
  open: boolean;
  note: string;
  via: LinkVia;
  onPress: (action: RemoteAction) => void;
  onDismiss: () => void;
}) {
  const sheet = useRef<ModalBottomSheetRef>(null);
  if (!open) return null;
  return (
    <ModalBottomSheet
      ref={sheet}
      onDismissRequest={onDismiss}
      containerColor={palette.surfaceContainerLow}
      contentColor={palette.onSurface}
      // A plain handle (SheetHandle): Material's ripple came out square.
      showDragHandle={false}
    >
      <SheetHandle />
      <Column
        modifiers={[fillMaxWidth(), padding(20, 4, 20, 28)]}
        horizontalAlignment="center"
        verticalArrangement={{ spacedBy: 16 }}
      >
        <Text style={typeScale.titleLarge} color={palette.onSurface}>
          Remote
        </Text>
        <Row verticalAlignment="center" horizontalArrangement={{ spacedBy: 6 }}>
          <Icon
            source={via === "nearby" ? require("@/assets/icons/bluetooth.xml") : require("@/assets/icons/wifi.xml")}
            size={16}
            tint={via === "nearby" ? palette.primary : palette.onSurfaceVariant}
          />
          <Text style={typeScale.labelMedium} color={via === "nearby" ? palette.primary : palette.onSurfaceVariant}>
            {viaLabel(via)}
          </Text>
        </Row>
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          Arrows move. OK selects. Home leaves settings.
        </Text>
        {note ? (
          <Text style={typeScale.bodyMedium} color={palette.primary}>
            {note}
          </Text>
        ) : null}
        <Column horizontalAlignment="center" verticalArrangement={{ spacedBy: 12 }}>
          <Row horizontalArrangement={{ spacedBy: 12 }}>
            <PadGap />
            <PadKey icon={require("@/assets/icons/arrow_upward.xml")} onPress={() => onPress("up")} />
            <PadGap />
          </Row>
          <Row horizontalArrangement={{ spacedBy: 12 }}>
            <PadKey icon={require("@/assets/icons/arrow_back.xml")} onPress={() => onPress("left")} />
            <PadKey label="OK" filled onPress={() => onPress("ok")} />
            <PadKey icon={require("@/assets/icons/arrow_back.xml")} turn={180} onPress={() => onPress("right")} />
          </Row>
          <Row horizontalArrangement={{ spacedBy: 12 }}>
            <PadGap />
            <PadKey icon={require("@/assets/icons/arrow_downward.xml")} onPress={() => onPress("down")} />
            <PadGap />
          </Row>
        </Column>
        <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 8 }}>
          <M3Button layout="inline" title="Home" onPress={() => onPress("home")} />
          <M3Button layout="inline" title="Settings" variant="outlined" onPress={() => onPress("settings")} />
        </Row>
        <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 8 }}>
          <M3Button layout="inline" title="Back" variant="outlined" onPress={() => onPress("back")} />
          <M3Button layout="inline" title="Identify" variant="outlined" onPress={() => onPress("identify")} />
        </Row>
        <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 8 }}>
          <M3Button layout="inline" title="Sleep" variant="outlined" onPress={() => onPress("sleep")} />
          <M3Button layout="inline" title="Wake" variant="outlined" onPress={() => onPress("wake")} />
        </Row>
        <M3Button title="Refresh" variant="outlined" onPress={() => onPress("refresh")} />
      </Column>
    </ModalBottomSheet>
  );
}

function PadGap() {
  return <Box modifiers={[size(PAD, PAD)]} />;
}

function PadKey({
  icon,
  label,
  filled,
  turn,
  onPress,
}: {
  icon?: number;
  label?: string;
  filled?: boolean;
  turn?: number;
  onPress: () => void;
}) {
  return (
    <Box
      modifiers={[
        size(PAD, PAD),
        clip(Shapes.RoundedCorner(PAD / 2)),
        background(filled ? palette.primary : palette.surfaceContainerHighest),
        clickable(onPress),
      ]}
      contentAlignment="center"
    >
      {label ? (
        <Text style={typeScale.titleMedium} color={filled ? palette.onPrimary : palette.onSurface}>
          {label}
        </Text>
      ) : (
        <Box modifiers={turn ? [rotate(turn)] : []} contentAlignment="center">
          <Icon source={icon!} size={28} tint={palette.onSurface} />
        </Box>
      )}
    </Box>
  );
}
