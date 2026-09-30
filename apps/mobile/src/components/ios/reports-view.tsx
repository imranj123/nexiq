import { useState } from "react";
import {
  Button,
  ContentUnavailableView,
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
  buttonStyle,
  font,
  foregroundStyle,
  frame,
  lineLimit,
  padding,
  shapes,
} from "@expo/ui/swift-ui/modifiers";
import type { UptimeDevice } from "@/lib/api";
import { palette } from "@/theme/material";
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
import { FILL } from "./shared";

/** Bars in the chart; more screens are listed below it but not charted. */
const MAX_BARS = 7;
/** The chart's plot height, and the stripe rhythm each bar is built from. */
const CHART_HEIGHT = 150;
const STRIPE = 6;
const STRIPE_GAP = 3;
const MAX_STRIPES = Math.floor((CHART_HEIGHT + STRIPE_GAP) / (STRIPE + STRIPE_GAP));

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
  onSelectScreen,
}: ReportsViewProps) {
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const charted = [...uptime].sort((a, b) => a.name.localeCompare(b.name)).slice(0, MAX_BARS);
  const best = charted.reduce<UptimeDevice | undefined>(
    (top, device) => (!top || device.uptime_pct > top.uptime_pct ? device : top),
    undefined,
  );
  const selected = charted.find((device) => device.device_id === selectedId) ?? best;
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
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL }), padding({ top: 80 })]}>
          <ProgressView />
          <CardCaption>Loading reports…</CardCaption>
        </VStack>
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

            <UptimeChart devices={charted} selectedId={selected?.device_id} onSelect={setSelectedId} />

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
              <CardCaption>{`Charting ${MAX_BARS} of ${uptime.length} screens — all are listed below.`}</CardCaption>
            ) : null}
          </Card>

          <CardHeading title="Per-screen uptime" count={uptime.length} />
          {[...uptime]
            .sort((a, b) => b.uptime_pct - a.uptime_pct)
            .map((device) => (
              <Card key={device.device_id} onPress={() => onSelectScreen(device.device_id)} spacing={0}>
                <CardRow>
                  <IconBubble systemName={device.online === false ? "tv" : "tv.fill"} emphasis={device.online !== false} size={40} />
                  <VStack alignment="leading" spacing={2}>
                    <CardTitle>{device.name || device.device_id}</CardTitle>
                    <CardCaption>{`${device.online_hours}h of ${device.expected_hours}h`}</CardCaption>
                  </VStack>
                  <Spacer />
                  <BigValue value={String(device.uptime_pct)} unit="%" size={30} />
                </CardRow>
              </Card>
            ))}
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
                  <CardCaption>{`${summary.devices} screens · ${summary.coverage_pct}% coverage`}</CardCaption>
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

/**
 * One striped bar per screen, bottom-aligned on a shared scale: a stripe is a
 * fixed slice of 100%, so a bar's height reads directly as uptime. The
 * selected bar takes the accent and a bolt, as the reference lights its month.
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
  return (
    <HStack spacing={8} alignment="bottom" modifiers={[frame({ maxWidth: FILL }), padding({ top: 4 })]}>
      {devices.map((device) => {
        const isSelected = device.device_id === selectedId;
        const pct = Math.min(100, Math.max(0, device.uptime_pct));
        // A zero still gets one stripe as a baseline, drawn faint, so an empty
        // day reads as "nothing" rather than as a small value.
        const stripes = Math.max(1, Math.round((pct / 100) * MAX_STRIPES));
        const ink = isSelected
          ? palette.primary
          : pct === 0
            ? { type: "hierarchical" as const, style: "quaternary" as const }
            : palette.surfaceContainerHighest;
        return (
          <Button key={device.device_id} onPress={() => onSelect(device.device_id)} modifiers={[buttonStyle("plain")]}>
            <VStack spacing={8} modifiers={[frame({ maxWidth: FILL })]}>
              <ZStack
                alignment="bottom"
                modifiers={[frame({ maxWidth: FILL, minHeight: CHART_HEIGHT, maxHeight: CHART_HEIGHT, alignment: "bottom" })]}
              >
                <VStack spacing={STRIPE_GAP} modifiers={[frame({ maxWidth: FILL })]}>
                  {Array.from({ length: stripes }, (_, index) => (
                    <RoundedRectangle
                      key={index}
                      cornerRadius={3}
                      modifiers={[foregroundStyle(ink), frame({ maxWidth: FILL, minHeight: STRIPE, maxHeight: STRIPE })]}
                    />
                  ))}
                </VStack>
                {isSelected ? (
                  <Image
                    systemName="bolt.fill"
                    modifiers={[
                      font({ size: 15, weight: "bold" }),
                      foregroundStyle(palette.onPrimary),
                      padding({ bottom: Math.max(8, stripes * (STRIPE + STRIPE_GAP) * 0.45) }),
                    ]}
                  />
                ) : null}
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
