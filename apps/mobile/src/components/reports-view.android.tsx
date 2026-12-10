import { reportOverview } from "@/lib/reports";
import { useState } from "react";
import { Box, Column, Row, Text } from "@expo/ui/jetpack-compose";
import {
  background,
  clickable,
  clip,
  fillMaxWidth,
  height,
  padding,
  Shapes,
  weight,
} from "@expo/ui/jetpack-compose/modifiers";
import type { UptimeDevice } from "@/lib/api";
import { typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
import { M3Button, M3Empty, M3Screen, M3Skeleton } from "@/components/m3";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardRow,
  CardTitle,
  Gap,
  Grow,
  IconBlob,
  StatusPill,
  stateColors,
  withAlpha,
} from "@/components/m3/cards.android";
import type { ReportsViewProps } from "./reports-view-types";

/** Keep the overview small; the full fleet lives in the uptime detail screen. */
const MAX_BARS = 7;
/** The chart's plot height, in dp. */
const CHART_HEIGHT = 150;

/**
 * Reports for Android, in the card language drawn in Material 3 Expressive:
 * fleet uptime on the headline card with a bar per screen (the best one lit
 * in the primary colour; tap a bar to read it), each screen's hours as its
 * own card, and proof of play, which says so plainly when players haven't
 * reported any yet. iOS draws the same layout in Liquid Glass
 * (`ios/reports-view.tsx`).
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
  onSelectScreen,
  onBack,
}: ReportsViewProps) {
  const palette = usePalette();
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const { charted, attention, attentionCount } = reportOverview(uptime);
  const selected = charted.find(device => device.device_id === selectedId) ?? charted[0];
  const average = uptime.length
    ? Math.round(uptime.reduce((sum, device) => sum + device.uptime_pct, 0) / uptime.length)
    : 0;
  const online = uptime.filter((device) => device.online).length;
  const hasOnline = uptime.some((device) => device.online !== undefined);

  return (
    <M3Screen
      title="Reports"
      subtitle="Uptime and proof of play · last 24 hours"
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
    >
      {loading ? (
        <M3Skeleton variant="cards" />
      ) : uptime.length === 0 ? (
        <M3Empty
          title="No uptime yet"
          icon={require("@/assets/icons/bar_chart.xml")}
          body="Uptime appears here once screens report to the cloud."
        />
      ) : (
        <>
          <Card tone="hero" spacing={16}>
            <CardRow>
              <Grow>
                <BigValue value={String(average)} unit="% uptime" tone="hero" />
                <CardCaption tone="hero">{`Across ${uptime.length} screen${uptime.length === 1 ? "" : "s"}`}</CardCaption>
              </Grow>
              <IconBlob icon={require("@/assets/icons/bolt.xml")} shape="burst" emphasis size={60} />
            </CardRow>
            {hasOnline ? <StatusPill tone="hero" color={stateColors(palette).online} label={`${online} online`} /> : null}
            <UptimeChart devices={charted} selectedId={selected?.device_id} onSelect={setSelectedId} />
            {selected ? (
              <CardRow>
                <Grow>
                  <CardTitle tone="hero">{selected.name || selected.device_id}</CardTitle>
                </Grow>
                <CardCaption tone="hero">{`${selected.online_hours}h of ${selected.expected_hours}h up`}</CardCaption>
              </CardRow>
            ) : null}
            {uptime.length > MAX_BARS ? (
              <CardCaption tone="hero">{`Charting ${MAX_BARS} of ${uptime.length} screens with lowest uptime; open All screen uptime for the full fleet.`}</CardCaption>
            ) : null}
          </Card>

          <CardHeading title="Needs attention" count={attentionCount} />
          {attention.map((device, index) => (
              <Column key={device.device_id}>
                {index > 0 ? <Gap size={8} /> : null}
                <Card onPress={() => onSelectScreen(device.device_id)}>
                  <CardRow>
                    <IconBlob
                      icon={device.online === false ? require("@/assets/icons/monitor.xml") : require("@/assets/icons/monitor_fill.xml")}
                      shape={device.online === false ? "circle" : "cookie"}
                      emphasis={device.online !== false}
                      size={44}
                    />
                    <Grow>
                      <CardTitle>{device.name || device.device_id}</CardTitle>
                      <CardCaption>{`${device.online_hours}h of ${device.expected_hours}h`}</CardCaption>
                    </Grow>
                    <BigValue value={String(device.uptime_pct)} unit="%" size={30} />
                  </CardRow>
                </Card>
              </Column>
            ))}
          {attentionCount === 0 ? <CardCaption>All screens are online with at least 99% uptime.</CardCaption> : attentionCount > 5 ? <CardCaption>{`Showing 5 of ${attentionCount} screens needing attention.`}</CardCaption> : null}
          <M3Button title={`All screen uptime (${uptime.length})`} variant="outlined" onPress={onOpenUptime} />
        </>
      )}

      {loading ? null : (
        <>
          <CardHeading title="Proof of play" />
          <Card tone={summary.total_plays > 0 ? "surface" : "tonal"}>
            <CardRow>
              <IconBlob icon={require("@/assets/icons/movie.xml")} shape="clover" size={44} emphasis={summary.total_plays > 0} />
              {summary.total_plays > 0 ? (
                <Grow>
                  <BigValue value={String(summary.total_plays)} unit="plays" size={34} />
                  <CardCaption>{`${summary.devices} screens · ${summary.coverage_pct}% coverage`}</CardCaption>
                </Grow>
              ) : (
                <Grow>
                  <CardTitle tone="tonal">No plays recorded yet</CardTitle>
                  <CardCaption tone="tonal">
                    Players report each item they show. Plays appear here once screens run scheduled content.
                  </CardCaption>
                </Grow>
              )}
            </CardRow>
          </Card>
        </>
      )}
    </M3Screen>
  );
}

/**
 * A bar per screen, bottom-aligned on a shared scale so a bar's height reads
 * directly as uptime. The selected bar takes the primary colour; a zero keeps
 * a thin baseline so it reads as "nothing" rather than as missing.
 */
function UptimeChart({
  devices,
  selectedId,
  onSelect,
}: {
  devices: UptimeDevice[];
  selectedId?: string;
  onSelect: (id: string) => void;
}) {
  const palette = usePalette();
  return (
    <Row modifiers={[fillMaxWidth(), padding(0, 4, 0, 0)]} horizontalArrangement={{ spacedBy: 8 }}>
      {devices.map((device) => {
        const isSelected = device.device_id === selectedId;
        const pct = Math.min(100, Math.max(0, device.uptime_pct));
        const barHeight = Math.max(8, Math.round((pct / 100) * CHART_HEIGHT));
        return (
          <Column
            key={device.device_id}
            modifiers={[weight(1), clickable(() => onSelect(device.device_id))]}
            horizontalAlignment="center"
            verticalArrangement={{ spacedBy: 8 }}
          >
            <Column modifiers={[fillMaxWidth(), height(CHART_HEIGHT)]} verticalArrangement="bottom">
              <Box
                modifiers={[
                  fillMaxWidth(),
                  height(barHeight),
                  clip(Shapes.RoundedCorner(12)),
                  background(
                    isSelected
                      ? palette.primary
                      : withAlpha(palette.onPrimaryContainer, pct === 0 ? 0.15 : 0.32),
                  ),
                ]}
              />
            </Column>
            <Text
              style={{ ...typeScale.labelMedium, fontWeight: isSelected ? "700" : "400" }}
              color={palette.onPrimaryContainer}
              maxLines={1}
              overflow="ellipsis"
            >
              {shortName(device.name || device.device_id)}
            </Text>
          </Column>
        );
      })}
    </Row>
  );
}

/** The first word of a screen's name, as the chart's axis label. */
function shortName(name: string): string {
  return name.split(/[\s-]+/)[0] ?? name;
}
