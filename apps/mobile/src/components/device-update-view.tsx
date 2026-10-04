import { notesLines } from "@/lib/update-steps";
import { formatBytes } from "@/components/device-format";
import { M3Button, M3Empty, M3Row, M3Screen, M3Section, M3Skeleton } from "@/components/m3";
import type { DeviceUpdateViewProps } from "@/components/device-update-view-types";

/**
 * The update sheet as a grouped list: what's new in the version, what happens
 * when it installs, and Update now. Android draws it as cards
 * (`device-update-view.android.tsx`).
 */
export function DeviceUpdateView({
  loading,
  device,
  update,
  busy,
  refreshing,
  onRefresh,
  error,
  onBack,
  onRetry,
  onDismissError,
  onInstall,
  onUpdateFromPhone,
  onHistory,
}: DeviceUpdateViewProps) {
  if (loading) {
    return (
      <M3Screen title="Software Update" onBack={onBack} refreshing={refreshing} onRefresh={onRefresh}>
        <M3Skeleton variant="detail" />
      </M3Screen>
    );
  }

  const rel = update?.available;
  if (!device || !update || !rel) {
    return (
      <M3Screen
        title="Software Update"
        onBack={onBack}
        refreshing={refreshing}
        onRefresh={onRefresh}
        snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      >
        {error ? (
          <M3Empty
            icon={require("@/assets/icons/wifi_off.xml")}
            title="Can’t check for updates"
            body="NEXIQ didn’t answer. Check your connection and try again."
          />
        ) : (
          <M3Empty
            icon={require("@/assets/icons/check_circle.xml")}
            title="Up to date"
            body={update?.version ? `This screen runs ${update.version}, the newest on its channel.` : "Nothing newer is available."}
          />
        )}
        {device ? <HistoryRow onPress={onHistory} /> : null}
      </M3Screen>
    );
  }

  const notes = notesLines(rel.notes);
  const released = rel.ready_at ? new Date(rel.ready_at).toLocaleDateString() : undefined;
  const current = update.version || "its current version";
  const name = device.name || "This screen";
  const installing = update.in_progress;

  return (
    <M3Screen
      title={`NEXIQ OS ${rel.version}`}
      subtitle={[released ? `Released ${released}` : undefined, rel.size ? formatBytes(rel.size) : undefined]
        .filter(Boolean)
        .join(" · ")}
      onBack={onBack}
      // The wavy bar while an update starts, and for as long as it installs.
      busy={busy || !!installing}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      footer={
        <>
          {installing ? (
            <M3Row
              index={0}
              count={1}
              title={`Installing ${installing.version}`}
              meta="The screen's page shows how far along it is."
              leadingIcon={require("@/assets/icons/system_update.xml")}
            />
          ) : device.online ? null : (
            <M3Row
              index={0}
              count={1}
              title={`${name} is offline`}
              meta="Update now needs the cloud. Carry it from this phone, or wait until the screen is back."
              leadingIcon={require("@/assets/icons/wifi_off.xml")}
            />
          )}
          {!installing && device.online ? (
            <M3Button title="Update now" onPress={onInstall} />
          ) : null}
          {!installing && update.download_url ? (
            <M3Button
              title="Update from this phone"
              variant={device.online ? "outlined" : "filled"}
              onPress={onUpdateFromPhone}
            />
          ) : null}
        </>
      }
    >
      <M3Section label="What's new" />
      {notes.length ? (
        notes.map((line, index) => (
          <M3Row
            key={`${index}-${line}`}
            index={index}
            count={notes.length}
            title={line}
            leadingIcon={require("@/assets/icons/check_circle.xml")}
          />
        ))
      ) : (
        <M3Row index={0} count={1} title="Improvements and fixes" />
      )}

      <M3Section label="What happens" />
      <M3Row
        index={0}
        count={3}
        title="It downloads while the screen plays"
        meta={rel.size ? `${formatBytes(rel.size)}, checked before it installs.` : "Checked before it installs."}
        leadingIcon={require("@/assets/icons/system_update.xml")}
      />
      <M3Row
        index={1}
        count={3}
        title="The screen restarts once"
        meta="About two minutes of nothing on the TV, in its update window if it has one."
        leadingIcon={require("@/assets/icons/restart_alt.xml")}
      />
      <M3Row
        index={2}
        count={3}
        title="It goes back if anything's wrong"
        meta={`If ${rel.version} doesn't start properly, the screen returns to ${current} on its own.`}
        leadingIcon={require("@/assets/icons/history.xml")}
      />

      <HistoryRow onPress={onHistory} />
    </M3Screen>
  );
}

function HistoryRow({ onPress }: { onPress: () => void }) {
  return (
    <>
      <M3Section label="History" />
      <M3Row
        index={0}
        count={1}
        title="Update history"
        meta="Past updates and how they went"
        leadingIcon={require("@/assets/icons/history.xml")}
        onPress={onPress}
      />
    </>
  );
}
