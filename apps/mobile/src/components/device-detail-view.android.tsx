import { haptic, withHaptic } from "@/lib/haptics";
import { useEffect, useRef, useState } from "react";
import { relativeTime } from "@/lib/relative-time";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import {
  Box,
  Button,
  FilledTonalButton,
  TextButton,
  Column,
  Icon,
  ModalBottomSheet,
  Row,
  Shape,
  Text,
  type ModalBottomSheetRef,
} from "@expo/ui/jetpack-compose";
import {
  background,
  clip,
  fillMaxWidth,
  defaultMinSize,
  width,
  weight,
  padding,
  Shapes,
  size,
  verticalScroll,
} from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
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
  onBack,
}: DeviceDetailViewProps) {
  const palette = usePalette();
  const [picking, setPicking] = useState<"layout" | "playlist" | null>(null);
  const [renaming, setRenaming] = useState(false);
  const [confirmingReboot, setConfirmingReboot] = useState(false);
  const [rebootSent, setRebootSent] = useState(false);
  const [remoteOpen, setRemoteOpen] = useState(false);
  const [remoteOutput, setRemoteOutput] = useState<string>();
  const [outputPicker, setOutputPicker] = useState<string | null>(null);
  const [remoteNote, setRemoteNote] = useState("");
  const noteTimer = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );

  const openRemote = (open: boolean, output?: string) => {
    if (open) setRemoteOutput(output);
    setRemoteOpen(open);
    // Bluetooth carries the screen's own keys; an HDMI output's go through the cloud.
    onRemoteOpen(open && !output);
  };

  async function remote(action: Parameters<typeof onRemote>[0], output?: string) {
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
  // Every HDMI output the screen reports or has an assignment for, with what
  // can be done to it from here.
  const identifiable = device.online && device.capabilities.includes("identify.output") ? health.activeHDMI : [];
  const outputs = [...new Set([...outputControls.map(({ port }) => port), ...identifiable])].map((port) => {
    const control = outputControls.find((item) => item.port === port);
    return {
      port,
      label: control?.label,
      assignable: !!control,
      remote: !!control?.remote,
      identify: identifiable.includes(port),
    };
  });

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
            output={remoteOutput}
            note={remoteNote}
            via={remoteOutput ? "internet" : remoteVia}
            onPress={(action) => void remote(action, remoteOutput)}
            onDismiss={() => openRemote(false)}
          />
          <M3Picker
            visible={outputPicker !== null}
            title={outputPicker ?? "HDMI assignment"}
            options={outputOptions}
            value={outputControls.find(({ port }) => port === outputPicker)?.selected ?? null}
            onChange={(id) => outputPicker && void onAssignOutput?.(outputPicker, id)}
            onDismiss={() => setOutputPicker(null)}
            icon={require("@/assets/icons/monitor.xml")}
            emptyTitle="No published content"
            emptyBody="Publish a playlist or layout before assigning it."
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
            color={device.online ? stateColors(palette).online : palette.error}
            label={device.online ? "Online" : "Offline"}
          />
        </CardRow>
        <CardCaption tone="hero">{`Last seen ${lastSeen}`}</CardCaption>
      </Card>

      <Card group={onChangeWifi ? "middle" : "bottom"} onPress={() => openRemote(true)}>
        <CardRow>
          <IconBlob
            icon={require("@/assets/icons/sensors.xml")}
            shape="cookie"
            size={44}
          />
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

      {outputs.length > 0 ? (
        <>
          {/* Each HDMI output is one part of a connected run: what it plays, its remote and Identify. */}
          <CardHeading title="HDMI outputs" count={outputs.length} />
          {outputs.map((output, index) => (
            <OutputCard
              key={output.port}
              port={output.port}
              label={output.label}
              group={groupOf(index, outputs.length)}
              onAssign={
                onAssignOutput && output.assignable
                  ? () => {
                      if (!busy) setOutputPicker(output.port);
                    }
                  : undefined
              }
              onRemote={output.remote ? () => openRemote(true, output.port) : undefined}
              onIdentify={output.identify ? () => void remote("identify", output.port) : undefined}
            />
          ))}
          {!remoteOpen && remoteNote ? <CardCaption>{remoteNote}</CardCaption> : null}
        </>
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
          <Card group="top">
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

      {/* Always reachable: the phone can carry an update over even when the cloud can't. */}
      <SoftwareCard software={software} onOpen={onOpenUpdate} group={hasTelemetry ? "bottom" : undefined} />

      {onSystemSettings || onHomePreferences ? (
        <>
          <CardHeading title="System" />
          {onSystemSettings ? (
            <LinkCard
              group={onHomePreferences ? "top" : undefined}
              icon={require("@/assets/icons/monitor.xml")}
              shape="clover"
              title="Display & recovery"
              caption="Display mode, outputs, management and recovery"
              onPress={onSystemSettings}
            />
          ) : null}
          {onHomePreferences ? (
            <LinkCard
              group={onSystemSettings ? "bottom" : undefined}
              icon={require("@/assets/icons/widgets.xml")}
              shape="puffy"
              title="Home preferences"
              caption="What the TV's Home shows, and in which order"
              onPress={onHomePreferences}
            />
          ) : null}
        </>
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
 * The screen's software, a compact entry: what it runs and what's new, the
 * steps of an update while one runs, and how the last one ended. Tapping it
 * opens Software Update, with installing, phone delivery and history.
 */
function SoftwareCard({
  software,
  onOpen,
  group,
}: {
  /** `null` when the cloud can't say: the page still checks and delivers. */
  software: UpdateSummary | null;
  onOpen: () => void;
  /** Connected under the LAN address, when the screen reports one. */
  group?: "bottom";
}) {
  const palette = usePalette();
  const tone = software?.available ? "tonal" : "surface";
  const failed = software?.outcome?.tone === "error";
  return (
    <Card tone={tone} group={group} onPress={onOpen}>
      <CardRow>
        <IconBlob
          icon={require("@/assets/icons/system_update.xml")}
          shape="puffy"
          emphasis={!!software?.available || !!software?.steps}
          size={44}
          tone={tone}
        />
        <Grow>
          <CardCaption tone={tone}>Software Update</CardCaption>
          <CardTitle tone={tone}>{software?.title ?? "Check software"}</CardTitle>
          <CardCaption tone={tone}>{software?.caption ?? "Versions, downloads and update history"}</CardCaption>
        </Grow>
        <Icon
          source={require("@/assets/icons/chevron_right.xml")}
          size={22}
          tint={tone === "tonal" ? palette.onSecondaryContainer : palette.onSurfaceVariant}
        />
      </CardRow>
      {software?.steps ? (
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
      {software?.outcome ? (
        <Row verticalAlignment="top" horizontalArrangement={{ spacedBy: 12 }}>
          <Icon
            source={failed ? require("@/assets/icons/error.xml") : require("@/assets/icons/check_circle.xml")}
            size={22}
            tint={failed ? palette.error : stateColors(palette).online}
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
      {software?.teaser && !software.outcome ? (
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          {`New: ${software.teaser}`}
        </Text>
      ) : null}
      {software?.available ? (
        <M3Button title={failed ? "Try again" : "See what's new"} onPress={onOpen} />
      ) : null}
    </Card>
  );
}

/** Where a card sits in a connected run of `count`; one alone keeps its own corners. */
function groupOf(index: number, count: number): "top" | "middle" | "bottom" | undefined {
  if (count < 2) return undefined;
  return index === 0 ? "top" : index === count - 1 ? "bottom" : "middle";
}

/** One HDMI output: what it plays (tap to change), with its remote and Identify. */
function OutputCard({
  port,
  label,
  group,
  onAssign,
  onRemote,
  onIdentify,
}: {
  port: string;
  label?: string;
  group?: "top" | "middle" | "bottom";
  onAssign?: () => void;
  onRemote?: () => void;
  onIdentify?: () => void;
}) {
  const palette = usePalette();
  return (
    <Card group={group} onPress={onAssign}>
      <CardRow>
        <IconBlob icon={require("@/assets/icons/cast.xml")} shape="circle" size={44} />
        <Grow>
          <CardCaption>{port}</CardCaption>
          <CardTitle>{label ?? "Connected"}</CardTitle>
        </Grow>
        {onAssign ? (
          <Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSurfaceVariant} />
        ) : null}
      </CardRow>
      {onRemote || onIdentify ? (
        <CardRow spacing={8}>
          {onRemote ? <RemoteActionKey label="Remote" onPress={onRemote} /> : null}
          {onIdentify ? <RemoteActionKey label="Identify" onPress={onIdentify} /> : null}
        </CardRow>
      ) : null}
    </Card>
  );
}

/** A card that opens another page, connected in a run like the others. */
function LinkCard({
  group,
  icon,
  shape,
  title,
  caption,
  onPress,
}: {
  group?: "top" | "middle" | "bottom";
  icon: number;
  shape: BlobShape;
  title: string;
  caption: string;
  onPress: () => void;
}) {
  const palette = usePalette();
  return (
    <Card group={group} onPress={onPress}>
      <CardRow>
        <IconBlob icon={icon} shape={shape} size={44} />
        <Grow>
          <CardTitle>{title}</CardTitle>
          <CardCaption>{caption}</CardCaption>
        </Grow>
        <Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSurfaceVariant} />
      </CardRow>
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
  const palette = usePalette();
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

const PAD = 76;

/** The on-screen remote: the same keys as a keyboard plugged into the display. */
function RemoteSheet({
  open,
  output,
  note,
  via,
  onPress,
  onDismiss,
}: {
  open: boolean;
  output?: string;
  note: string;
  via: LinkVia;
  onPress: (action: RemoteAction) => void;
  onDismiss: () => void;
}) {
  const palette = usePalette();
  const sheet = useRef<ModalBottomSheetRef>(null);
  const closing = useRef(false);
  const insets = useSafeAreaInsets();
  const [displayActions, setDisplayActions] = useState(false);
  useEffect(() => {
    if (open) closing.current = false;
  }, [open]);
  if (!open) return null;

  // The swipe is the request. Hide plays the sheet's spring, and only then
  // does the parent drop it — unmounting here would cut that short.
  function dismiss() {
    if (closing.current) return;
    closing.current = true;
    const host = sheet.current;
    if (!host) {
      onDismiss();
      return;
    }
    void host
      .hide()
      .catch(() => {})
      .finally(onDismiss);
  }

  return (
    <ModalBottomSheet
      ref={sheet}
      onDismissRequest={dismiss}
      skipPartiallyExpanded
      containerColor={palette.surfaceContainerLow}
      contentColor={palette.onSurface}
      // A plain handle (SheetHandle): Material's ripple came out square.
      showDragHandle={false}
    >
      <SheetHandle />
      <Column
        modifiers={[fillMaxWidth(), padding(20, 0, 20, 16 + insets.bottom), verticalScroll()]}
        horizontalAlignment="center"
        verticalArrangement={{ spacedBy: 12 }}
      >
        <Row modifiers={[fillMaxWidth()]} verticalAlignment="center">
          <Text modifiers={[weight(1)]} style={typeScale.titleLarge} color={palette.onSurface}>
            {output ? `Remote · ${output}` : "Remote"}
          </Text>
          <TextButton onClick={() => { haptic("press"); dismiss(); }} colors={{ contentColor: palette.primary }}>
            <Text style={typeScale.labelLarge}>Done</Text>
          </TextButton>
        </Row>
        <Row modifiers={[fillMaxWidth()]} verticalAlignment="center" horizontalArrangement={{ spacedBy: 6 }}>
          <Icon
            source={via === "nearby" ? require("@/assets/icons/bluetooth.xml") : require("@/assets/icons/wifi.xml")}
            size={16}
            tint={via === "nearby" ? palette.primary : palette.onSurfaceVariant}
          />
          <Text style={typeScale.labelMedium} color={via === "nearby" ? palette.primary : palette.onSurfaceVariant}>
            {viaLabel(via)}
          </Text>
        </Row>
        <Text minLines={2} modifiers={[fillMaxWidth()]} style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          {note || "Use arrows to move and OK to select."}
        </Text>
        <Column
          horizontalAlignment="center"
          verticalArrangement={{ spacedBy: 4 }}
          modifiers={[clip(Shapes.RoundedCorner(32)), background(palette.surfaceContainer), padding(12, 12, 12, 12)]}
        >
          <Row horizontalArrangement={{ spacedBy: 4 }}>
            <PadGap />
            <PadKey label="↑" description="Up" onPress={() => onPress("up")} />
            <PadGap />
          </Row>
          <Row horizontalArrangement={{ spacedBy: 4 }} verticalAlignment="center">
            <PadKey label="←" description="Left" onPress={() => onPress("left")} />
            <PadKey label="OK" filled onPress={() => onPress("ok")} />
            <PadKey label="→" description="Right" onPress={() => onPress("right")} />
          </Row>
          <Row horizontalArrangement={{ spacedBy: 4 }}>
            <PadGap />
            <PadKey label="↓" description="Down" onPress={() => onPress("down")} />
            <PadGap />
          </Row>
        </Column>
        <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 8 }} verticalAlignment="center">
          <RemoteActionKey label="Back" onPress={() => onPress("back")} />
          {output
            ? <RemoteActionKey label="Identify" onPress={() => onPress("identify")} />
            : <>
              <RemoteActionKey label="Home" onPress={() => onPress("home")} />
              <RemoteActionKey label="Settings" onPress={() => onPress("settings")} />
            </>}
        </Row>
        {!output && <TextButton
          modifiers={[fillMaxWidth(), defaultMinSize({ minHeight: 48 })]}
          onClick={withHaptic(() => setDisplayActions((shown) => !shown), "selection")}
          colors={{ contentColor: palette.primary }}
        >
          <Text style={typeScale.labelLarge}>{displayActions ? "Hide display controls ▴" : "Display controls ▾"}</Text>
        </TextButton>}
        {!output && displayActions ? <>
          <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 8 }}>
            <RemoteActionKey label="Identify" onPress={() => onPress("identify")} />
            <RemoteActionKey label="Refresh" onPress={() => onPress("refresh")} />
          </Row>
          <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 8 }}>
            <RemoteActionKey label="Sleep" onPress={() => onPress("sleep")} />
            <RemoteActionKey label="Wake" onPress={() => onPress("wake")} />
          </Row>
        </> : null}
      </Column>
    </ModalBottomSheet>
  );
}

/** Secondary keys grow vertically when accessibility text wraps. */
function RemoteActionKey({ label, onPress }: { label: string; onPress: () => void }) {
  const palette = usePalette();
  return <FilledTonalButton
    modifiers={[weight(1), defaultMinSize({ minHeight: 48 })]}
    contentPadding={{ start: 12, end: 12, top: 12, bottom: 12 }}
    onClick={withHaptic(onPress)}
    shape={Shape.Pill({})}
    colors={{ containerColor: palette.surfaceContainerHigh, contentColor: palette.onSurface }}
  >
    <Text style={{ ...typeScale.labelLarge, textAlign: "center" }} color={palette.onSurface}>{label}</Text>
  </FilledTonalButton>;
}

function PadGap() {
  return <Box modifiers={[size(PAD, PAD)]} />;
}

/** Text glyphs draw synchronously; directional names remain readable by TalkBack. */
function PadKey({
  description,
  label,
  filled,
  onPress,
}: {
  description?: string;
  label: string;
  filled?: boolean;
  onPress: () => void;
}) {
  const palette = usePalette();
  const color = filled ? palette.onPrimary : palette.onSurface;
  return (
    <Button
      modifiers={[width(PAD), defaultMinSize({ minHeight: PAD })]}
      contentPadding={{ start: 4, end: 4, top: 8, bottom: 8 }}
      onClick={withHaptic(onPress)}
      // A pill fills taller bounds too, preserving the label at large text sizes.
      // SDK 58's Circle additionally defaults to a zero radius and hides content.
      shape={Shape.Pill({})}
      colors={{
        containerColor: filled
          ? palette.primary
          : palette.surfaceContainerHighest,
        contentColor: color,
      }}
    >
      <Column horizontalAlignment="center">
        <Text
          style={{ fontSize: filled ? 22 : 30, fontWeight: "600" }}
          color={color}
        >
          {label}
        </Text>
        {description ? (
          <Text style={typeScale.labelMedium} color={color}>
            {description}
          </Text>
        ) : null}
      </Column>
    </Button>
  );
}
