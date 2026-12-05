import { reportOverview } from "@/lib/reports";
import {
  M3Button,
  M3Empty,
  M3Meter,
  M3Screen,
  M3Section,
  M3Skeleton,
  M3Stat,
  M3StatRow,
} from "@/components/m3";
import type { ReportsViewProps } from "./reports-view-types";

/**
 * Reports for Android (and web): Material stat tiles over per-screen uptime
 * meters. iOS draws its own, in `ios/reports-view.tsx`.
 */
export function ReportsView({
  loading,
  summary,
  uptime,
  error,
  onRetry,
  onDismissError,
  refreshing,
  onRefresh,
  onOpenUptime,
  onBack,
}: ReportsViewProps) {
  return (
    <M3Screen
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      title="Reports"
      subtitle="Proof of play and uptime"
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
    >
      <M3StatRow>
        <M3Stat label="Plays" value={String(summary.total_plays)} />
        <M3Stat label="Devices" value={String(summary.devices)} />
        <M3Stat label="Coverage" value={`${summary.coverage_pct}%`} />
      </M3StatRow>

      <M3Section label="Uptime" />
      {loading ? (
        <M3Skeleton variant="cards" />
      ) : uptime.length === 0 ? (
        <M3Empty
          title="No uptime data"
          icon={require("@/assets/icons/bar_chart.xml")}
          body="Device uptime percentages will appear here."
        />
      ) : (
        reportOverview(uptime).attention.map((device) => (
          <M3Meter
            key={device.device_id}
            label={device.name || device.device_id}
            pct={device.uptime_pct}
            caption={`${device.online_hours}h / ${device.expected_hours}h`}
          />
        ))
      )}
      {!loading && uptime.length ? <M3Button title={`All screen uptime (${uptime.length})`} onPress={onOpenUptime} /> : null}
    </M3Screen>
  );
}
