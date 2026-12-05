import { useRef, useState } from "react";
import { relativeTime } from "@/lib/relative-time";
import {
  M3Button,
  M3Dialog,
  M3Empty,
  M3Fab,
  M3Meter,
  M3Picker,
  M3PickerRow,
  M3Row,
  M3Screen,
  M3Section,
  M3Skeleton,
  M3Stat,
  M3StatRow,
} from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import type { RemoteAction } from "@/lib/api";
import { RemoteSheet } from "./remote-sheet";
import type { DeviceDetailViewProps } from "./device-detail-types";
import {
  describeUpdate,
  deviceHealth,
  formatStorage,
  formatUptime,
} from "./device-format";

/**
 * A screen's detail for Android (and web): the Material 3 Expressive layout —
 * connected rows, a Reboot FAB with its confirmation, bottom-sheet pickers.
 * iOS draws its own, in `ios/device-detail-view.tsx`.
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
  update,
  lastUpdate,
  onOpenUpdate,
  onChangeWifi,
  onHomePreferences,
  onSystemSettings,
  onOpenLayout,
  onBack,
}: DeviceDetailViewProps) {
  const [name, setName] = useState(device?.name ?? "");
  const [picking, setPicking] = useState<"layout" | "playlist" | null>(null);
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
      <M3Screen title="Screen" onBack={onBack}>
        <M3Skeleton variant="detail" />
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

  const tel = device.telemetry;
  const hasTelemetry = !!tel && Object.keys(tel).length > 0;
  const health = deviceHealth(tel);
  const software = describeUpdate(update, device.online, lastUpdate);
  const identifiable = device.online && device.capabilities.includes("identify.output") ? health.activeHDMI : [];
  const rename = () => {
    if (name.trim()) void onRename(name.trim());
  };

  return (
    <M3Screen
      title={device.name || device.id}
      subtitle={`${device.model || device.id} · last seen ${
        device.last_seen ? relativeTime(device.last_seen) : "—"
      }`}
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
            icon={require("@/assets/icons/inbox.xml")}
            emptyTitle="No playlists yet"
            emptyBody="Playlists are created in the cloud console."
          />
          <RemoteSheet
            visible={remoteOpen}
            output={remoteOutput}
            note={remoteNote}
            onPress={(action) => void remote(action, remoteOutput)}
            via={remoteOutput ? "internet" : remoteVia}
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
          <M3Dialog
            visible={confirmingReboot}
            title="Reboot screen?"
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
      <M3Row
        index={0}
        count={1}
        title={device.online ? "Online" : "Offline"}
        meta={device.online ? "Reporting to the cloud" : "No recent contact"}
        badge={{
          label: device.online ? "Live" : "Down",
          tone: device.online ? "positive" : "neutral",
        }}
      />

      {hasTelemetry ? (
        <>
          <M3Section label="Telemetry" />
          <M3StatRow>
            <M3Stat label="Uptime" value={formatUptime(health.uptimeSec)} />
            <M3Stat label="Storage" value={formatStorage(health.freeMB)} />
            <M3Stat
              label="Wi-Fi"
              value={
                health.signal.unit
                  ? `${health.signal.value} ${health.signal.unit}`
                  : (health.ssid ?? "—")
              }
            />
          </M3StatRow>
          <M3Row
            index={0}
            count={1}
            title="LAN address"
            meta={health.address ?? "—"}
          />
        </>
      ) : null}

      <M3Section label="Software" />
      <M3Row
        index={0}
        count={1}
        title={software?.title ?? "Software Update"}
        meta={software?.caption ?? "Versions, downloads and update history"}
        leadingIcon={require("@/assets/icons/system_update.xml")}
        onPress={onOpenUpdate}
        caption={software?.teaser && !software.outcome ? `New: ${software.teaser}` : undefined}
        badge={
          software?.available
            ? { label: "Update", tone: "warning" }
            : undefined
        }
      />
      {software?.steps?.map((step, index, steps) => (
        <M3Row
          key={step.label}
          index={index}
          count={steps.length}
          title={step.label}
          meta={step.state === "done" ? "Done" : step.state === "active" ? "Now" : "Next"}
          actions={
            step.progress != null ? <M3Meter label={step.label} pct={step.progress * 100} /> : undefined
          }
        />
      ))}
      {software?.outcome ? (
        <M3Row
          index={0}
          count={1}
          title={software.outcome.title}
          meta={software.outcome.body}
          caption={software.outcome.detail}
          badge={{
            label: software.outcome.tone === "error" ? "Failed" : "Done",
            tone: software.outcome.tone === "error" ? "warning" : "positive",
          }}
        />
      ) : null}
      {software?.available ? (
        <M3Button
          title={software.outcome?.tone === "error" ? "Try again" : "See what's new"}
          onPress={onOpenUpdate}
        />
      ) : null}

      <M3Section label="Remote" />
      <M3Button title="Open remote" onPress={() => openRemote(true)} />
      {onChangeWifi ? (
        <M3Row
          index={0}
          count={1}
          title="Wi-Fi"
          meta={health.ssid ? `On ${health.ssid} · Change` : "Change the network"}
          onPress={onChangeWifi}
        />
      ) : null}

      {outputControls.length > 0 || identifiable.length > 0 ? (
        <>
          <M3Section label="HDMI outputs" />
          {onAssignOutput
            ? outputControls.map(({ port, label }) => (
                <M3PickerRow key={port} label={port} value={label} onPress={() => { if (!busy) setOutputPicker(port); }} />
              ))
            : null}
          {outputControls.filter(({ remote }) => remote).map(({ port }) => (
            <M3Button key={port} title={`Remote · ${port}`} variant="outlined" onPress={() => openRemote(true, port)} />
          ))}
          {identifiable.map((port) => (
            <M3Button key={port} title={`Identify ${port}`} variant="outlined" onPress={() => void remote("identify", port)} />
          ))}
          {!remoteOpen && remoteNote ? <M3Row title={remoteNote} index={0} count={1} /> : null}
        </>
      ) : null}

      {onSystemSettings || onHomePreferences ? (
        <>
          <M3Section label="System" />
          {onSystemSettings ? (
            <M3Row
              index={0}
              count={onHomePreferences ? 2 : 1}
              title="Display & recovery"
              meta="Display mode, outputs, management and recovery"
              onPress={onSystemSettings}
            />
          ) : null}
          {onHomePreferences ? (
            <M3Row
              index={onSystemSettings ? 1 : 0}
              count={onSystemSettings ? 2 : 1}
              title="Home preferences"
              meta="What the TV's Home shows, and in which order"
              onPress={onHomePreferences}
            />
          ) : null}
        </>
      ) : null}

      <M3Section label="Name" />
      <M3Field
        label="Screen name"
        initialValue={device.name || ""}
        onChangeText={setName}
        onSubmit={rename}
      />
      <M3Button
        title="Save name"
        onPress={rename}
        disabled={!name.trim() || name.trim() === device.name}
      />

      <M3Section label="Layout" />
      <M3PickerRow
        label="Assigned layout"
        value={
          layoutOptions.find(
            (option) => option.id === (device.layout_id ?? null),
          )?.label
        }
        placeholder="Not set"
        onPress={() => setPicking("layout")}
      />
      <M3Button
        title={device.layout_id ? "Edit zone content" : "Browse layouts"}
        variant="outlined"
        onPress={onOpenLayout}
      />

      <M3Section label="Playlist" />
      <M3PickerRow
        label="Assigned playlist"
        value={
          playlistOptions.find(
            (option) => option.id === (device.playlist_id ?? null),
          )?.label
        }
        placeholder="Not set"
        onPress={() => setPicking("playlist")}
      />
    </M3Screen>
  );
}
