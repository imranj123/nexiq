import { notesLines } from "@/lib/update-steps";
import { describeUpdate, formatBytes } from "@/components/device-format";
import { M3Button, M3Empty, M3Meter, M3Row, M3Screen, M3Section, M3Skeleton } from "@/components/m3";
import type { DeviceUpdateViewProps } from "@/components/device-update-view-types";

/**
 * Software Update as a grouped list: the screen's status and when it was last
 * checked, an update's live steps and how the last one ended, what's new in
 * the version and what happens when it installs, with Update now and Update
 * from this phone pinned to the foot. Android draws it as cards
 * (`device-update-view.android.tsx`), iOS in `ios/device-update-view.tsx`.
 */
export function DeviceUpdateView({
  loading,
  device,
  update,
  lastUpdate,
  checkedAt,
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

  if (!device || !update) {
    // Nothing to show: what went wrong goes to the snackbar, with Retry.
    return (
      <M3Screen
        title="Software Update"
        onBack={onBack}
        refreshing={refreshing}
        onRefresh={onRefresh}
        snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      >
        <M3Empty
          icon={require("@/assets/icons/wifi_off.xml")}
          title="Can’t check for updates"
          body="NEXIQ didn’t answer. Check your connection and try again."
        />
        {device ? <HistoryRow onPress={onHistory} /> : null}
      </M3Screen>
    );
  }

  const software = describeUpdate(update, device.online, lastUpdate);
  const rel = update.available;
  const installing = update.in_progress;
  const notes = notesLines(rel?.notes);
  const name = device.name || "This screen";
  const released = rel?.ready_at ? new Date(rel.ready_at).toLocaleDateString() : undefined;
  const current = update.version || "its current version";
  const canInstall = !!rel && !installing && device.online && update.can_update;
  const canCarry = !!rel && !installing && !!update.download_url;

  return (
    <M3Screen
      title="Software Update"
      subtitle={name}
      onBack={onBack}
      // The wavy bar while an update starts, and for as long as it installs.
      busy={busy || !!installing}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      footer={
        canInstall || canCarry ? (
          <>
            {canInstall ? <M3Button title="Update now" disabled={busy} onPress={onInstall} /> : null}
            {canCarry ? (
              <M3Button
                title="Update from this phone"
                disabled={busy}
                variant={canInstall ? "outlined" : "filled"}
                onPress={onUpdateFromPhone}
              />
            ) : null}
          </>
        ) : undefined
      }
    >
      <M3Section label="Update status" />
      <M3Row
        index={0}
        count={2}
        title={software?.title ?? "Automatic updates unavailable"}
        meta={software?.caption ?? "This screen cannot install updates through the cloud."}
        caption={refreshing ? "Checking for updates…" : checkedAt != null ? `Last checked ${new Date(checkedAt).toLocaleString()}` : "Not checked yet"}
        leadingIcon={require("@/assets/icons/system_update.xml")}
      />
      <M3Row
        index={1}
        count={2}
        title="NEXIQ OS"
        meta={`Installed version · ${update.version || "Not reported yet"}`}
        leadingIcon={require("@/assets/icons/check_circle.xml")}
      />
      {!device.online ? (
        <M3Row
          index={0}
          count={1}
          title={`${name} is offline`}
          meta={canCarry ? "Update now needs the cloud. Carry it from this phone, or wait until the screen is back." : "Software information reflects its last report."}
          leadingIcon={require("@/assets/icons/wifi_off.xml")}
        />
      ) : null}
      {device.online && rel && !update.can_update ? (
        <M3Row
          index={0}
          count={1}
          title="Cloud updates unavailable"
          meta={update.download_url ? "Carry the update from this phone instead." : "This screen cannot start updates through the cloud."}
        />
      ) : null}

      {installing && software?.steps ? (
        <>
          <M3Section label="Update progress" />
          {installing.phase === "offered" || installing.phase === "deferred" ? (
            <M3Row
              index={0}
              count={1}
              title={installing.phase === "deferred" ? "Waiting for the install window" : "Waiting for the screen to begin"}
              meta="You can leave this page and check back anytime."
            />
          ) : null}
          {software.steps.map((step, index, steps) => (
            <M3Row
              key={step.label}
              index={index}
              count={steps.length}
              title={step.progress != null ? `${step.label} · ${Math.round(step.progress * 100)}%` : step.label}
              meta={step.state === "done" ? "Done" : step.state === "active" ? "In progress" : "Next"}
              leadingIcon={step.state === "done" ? require("@/assets/icons/check_circle.xml") : step.state === "active" ? require("@/assets/icons/pending.xml") : require("@/assets/icons/radio_button_unchecked.xml")}
              actions={step.progress != null ? <M3Meter label={step.label} pct={step.progress * 100} /> : undefined}
            />
          ))}
        </>
      ) : null}

      {software?.outcome ? (
        <>
          <M3Section label="Last update" />
          <M3Row
            index={0}
            count={1}
            title={software.outcome.title}
            meta={software.outcome.body}
            caption={software.outcome.detail}
            leadingIcon={software.outcome.tone === "error" ? require("@/assets/icons/error.xml") : require("@/assets/icons/check_circle.xml")}
            badge={{
              label: software.outcome.tone === "error" ? "Failed" : software.outcome.tone === "positive" ? "Updated" : "Cancelled",
              tone: software.outcome.tone === "error" ? "warning" : software.outcome.tone === "positive" ? "positive" : "neutral",
            }}
          />
        </>
      ) : null}

      {rel && !installing ? (
        <>
          <M3Section label={`What's new in ${rel.version}`} />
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
            <M3Row
              index={0}
              count={1}
              title="Improvements and fixes"
              meta={[released ? `Released ${released}` : undefined, rel.size ? formatBytes(rel.size) : undefined].filter(Boolean).join(" · ") || undefined}
            />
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
        </>
      ) : null}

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
