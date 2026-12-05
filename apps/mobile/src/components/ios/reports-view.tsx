import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { haptic } from "@/lib/haptics";
import { reportOverview } from "@/lib/reports";
import { useState } from "react";
import {
  Button,
  ContentUnavailableView,
  Divider,
  HStack,
  Image,
  ProgressView,
  RoundedRectangle,
  Spacer,
  Text,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  background,
  animation,
  Animation,
  accessibilityLabel,
  buttonStyle,
  font,
  foregroundStyle,
  frame,
  lineLimit,
  padding,
  shapes,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import type { UptimeDevice } from "@/lib/api";
import { usePalette } from "@/theme/use-palette";
import type { ReportsViewProps } from "../reports-view-types";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardPage,
  CardRow,
  CardTitle,
  IconBubble,
} from "./surfaces";
import { M3Skeleton } from "@/components/m3";
import { FILL } from "./shared";

/** Keep the overview small; the full fleet lives in the uptime detail screen. */
const MAX_BARS = 7;
/** The chart's plot height. Bars are solid, like Screen Time's weekday chart. */
const CHART_HEIGHT = 132;

/**
 * Reports for iOS, in the NEXIQ card language: fleet uptime as the headline
 * figure, a striped bar per screen with the best one lit in the accent (tap a
 * bar to read it), each screen's hours as its own card, and proof of play —
 * which says so plainly when players haven't reported any yet.
 *
 * The cloud reports on the last 24 hours from each screen's latest session;
 * that is the period named in the bar's subtitle.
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
    <CardPage
      title="Reports"
      subtitle="Uptime and proof of play · last 24 hours"
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
    >
      {loading ? (
        <M3Skeleton variant="cards" />
      ) : uptime.length === 0 ? (
        <ContentUnavailableView
          title="No Uptime Yet"
          systemImage="chart.bar"
          description="Uptime appears here once screens report to the cloud."
        />
      ) : (
        <>
          <Card spacing={14}>
            <CardRow>
              <VStack alignment="leading" spacing={4}>
                <BigValue value={String(average)} unit="% uptime" size={52} />
                <HStack spacing={8}>
                  <CardCaption>{`Across ${uptime.length} screen${uptime.length === 1 ? "" : "s"}`}</CardCaption>
                  {hasOnline ? <InkPill label={`${online} online`} /> : null}
                </HStack>
              </VStack>
              <Spacer />
              <IconBubble systemName="bolt.fill" emphasis size={48} />
            </CardRow>

            {charted.length === 1 ? <ProgressView value={Math.min(1, Math.max(0, charted[0].uptime_pct / 100))} modifiers={[tint(palette.primary), accessibilityLabel(`${charted[0].name || charted[0].device_id}, ${charted[0].uptime_pct}% uptime`)]} /> : <UptimeChart devices={charted} selectedId={selected?.device_id} onSelect={(id) => { if (id !== selected?.device_id) { haptic("selection"); setSelectedId(id); } }} />}

            {selected ? (
              <HStack spacing={6} modifiers={[frame({ maxWidth: FILL })]}>
                <Text modifiers={[font({ textStyle: "subheadline", weight: "semibold" }), lineLimit(1)]}>
                  {selected.name || selected.device_id}
                </Text>
                <Spacer />
                <CardCaption>{`${selected.online_hours}h of ${selected.expected_hours}h up`}</CardCaption>
              </HStack>
            ) : null}
            {uptime.length > MAX_BARS ? (
              <CardCaption>{`Charting ${MAX_BARS} of ${uptime.length} screens with lowest uptime; open All screen uptime for the full fleet.`}</CardCaption>
            ) : null}
          </Card>

          <CardHeading title="Needs attention" count={attentionCount} />
          {attentionCount === 0 ? (
            <CardCaption>All screens are online with at least 99% uptime.</CardCaption>
          ) : (
            <Card spacing={0} inset={4}>
              {attention.map((device, index) => (
                <VStack key={device.device_id} spacing={0}>
                  {index > 0 ? <Divider /> : null}
                  <Button onPress={() => onSelectScreen(device.device_id)} modifiers={[buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 })]}>
                    <CardRow interactive>
                      <IconBubble systemName={device.online === false ? "tv" : "tv.fill"} emphasis={device.online !== false} size={36} />
                      <VStack alignment="leading" spacing={2}>
                        <CardTitle>{device.name || device.device_id}</CardTitle>
                        <CardCaption>{`${device.online_hours}h of ${device.expected_hours}h`}</CardCaption>
                      </VStack>
                      <Spacer />
                      <Text modifiers={[font({ textStyle: "title3", weight: "semibold", design: "rounded" })]}>{`${device.uptime_pct}%`}</Text>
                    </CardRow>
                  </Button>
                </VStack>
              ))}
            </Card>
          )}
          {attentionCount > 5 ? <CardCaption>{`Showing 5 of ${attentionCount} screens needing attention.`}</CardCaption> : null}
          <Card onPress={onOpenUptime} spacing={0}>
            <CardRow interactive>
              <CardTitle>{`All screen uptime (${uptime.length})`}</CardTitle>
              <Spacer />
              <Image systemName="chevron.right" modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
            </CardRow>
          </Card>
        </>
      )}

      {loading ? null : (
        <>
          <CardHeading title="Proof of play" />
          <Card>
            <CardRow>
              <IconBubble systemName="play.rectangle.on.rectangle" size={40} />
              {summary.total_plays > 0 ? (
                <VStack alignment="leading" spacing={2}>
                  <BigValue value={String(summary.total_plays)} unit="plays" size={34} />
                  <CardCaption>{`${summary.devices} screen${summary.devices === 1 ? "" : "s"} · ${summary.coverage_pct}% coverage`}</CardCaption>
                </VStack>
              ) : (
                <VStack alignment="leading" spacing={2}>
                  <CardTitle>No plays recorded yet</CardTitle>
                  <CardCaption>Players report each item they show. Plays appear here once screens run scheduled content.</CardCaption>
                </VStack>
              )}
              <Spacer />
            </CardRow>
          </Card>
        </>
      )}
    </CardPage>
  );
}

/** One solid bar per screen. The selected bar takes the accent. */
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
  const { reducedMotion } = useAccessibilityPreferences();
  return (
    <HStack spacing={8} alignment="bottom" modifiers={[frame({ maxWidth: FILL }), padding({ top: 4 })]}>
      {devices.map((device) => {
        const isSelected = device.device_id === selectedId;
        const pct = Math.min(100, Math.max(0, device.uptime_pct));
        const height = Math.max(6, (pct / 100) * CHART_HEIGHT);
        const ink = isSelected ? palette.primary : palette.surfaceContainerHighest;
        return (
          <Button key={device.device_id} onPress={() => onSelect(device.device_id)} modifiers={[buttonStyle("plain"), accessibilityLabel(`${device.name || device.device_id}, ${device.uptime_pct}% uptime`), ...(!reducedMotion ? [animation(Animation.spring({ duration: 0.35, bounce: 0.15 }), isSelected)] : [])]}>
            <VStack spacing={8} alignment="center" modifiers={[frame({ maxWidth: FILL })]}>
              <ZStack alignment="bottom" modifiers={[frame({ maxWidth: FILL, minHeight: CHART_HEIGHT, maxHeight: CHART_HEIGHT, alignment: "bottom" })]}>
                <RoundedRectangle
                  cornerRadius={8}
                  modifiers={[
                    foregroundStyle(ink),
                    frame({ maxWidth: FILL, minHeight: height, maxHeight: height }),
                    ...(!reducedMotion ? [animation(Animation.spring({ duration: 0.35, bounce: 0.12 }), height)] : []),
                  ]}
                />
              </ZStack>
              <Text
                modifiers={[
                  font({ textStyle: "caption", weight: isSelected ? "bold" : "regular" }),
                  foregroundStyle(isSelected ? { type: "hierarchical", style: "primary" } : { type: "hierarchical", style: "secondary" }),
                  lineLimit(1),
                ]}
              >
                {shortName(device.name || device.device_id)}
              </Text>
            </VStack>
          </Button>
        );
      })}
    </HStack>
  );
}

/** The first word of a screen's name, as the chart's axis label. */
function shortName(name: string): string {
  return name.split(/[\s-]+/)[0] ?? name;
}

/** A small pill that inverts its card, like the reference's "3%". */
function InkPill({ label }: { label: string }) {
  const palette = usePalette();
  return (
    <Text
      modifiers={[
        font({ textStyle: "caption", weight: "semibold" }),
        padding({ horizontal: 9, vertical: 3 }),
        foregroundStyle(palette.surfaceContainer),
        background(palette.onSurface, shapes.capsule()),
      ]}
    >
      {label}
    </Text>
  );
}
