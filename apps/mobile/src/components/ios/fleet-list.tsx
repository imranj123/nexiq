import { haptic } from "@/lib/haptics";
import { Stack } from "expo-router";
import { Capsule, HStack, Image, Spacer, VStack } from "@expo/ui/swift-ui";
import { font, foregroundStyle, frame, padding } from "@expo/ui/swift-ui/modifiers";
import type { Device } from "@/lib/api";
import { usePalette } from "@/theme/use-palette";
import { M3Appear, M3Banner, M3Empty, M3Skeleton } from "@/components/m3";
import { FLEET_FILTERS, type FleetListProps } from "../fleet-list-types";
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
  headlineTint,
} from "./surfaces";
import { useCountTo } from "@/lib/count-to";
import { StarField } from "@/components/star-field";
import { StyleSheet, View } from "react-native";
import { FILL } from "./shared";

/**
 * Online/offline keeps a fixed green, never the accent: a screen must never
 * read as fine because of a theme colour (see AGENTS.md).
 */
const ONLINE = "#34c759";

/** A tick per screen in the hero card — enough to read at a glance. */
const MAX_TICKS = 24;

/**
 * Fleet for iOS, in the NEXIQ card language: a dark hero card with how much of
 * the fleet is live, what needs attention first, then every screen as a card.
 *
 * The navigation bar carries the context: the venue's bubble on the left (set
 * for every tab root by `tabRootOptions`), the status filter on the right, and
 * "Main Venue · Updated just now" as the bar's native subtitle.
 */
export function FleetList({
  devices,
  total,
  onlineCount,
  filter,
  onFilterChange,
  playlistName,
  deliveryLabel,
  lastSeen,
  attentionCount,
  loading,
  refreshing,
  onRefresh,
  onSelect,
  error,
  onRetry,
  onDismissError,
  venue,
  updatedAt,
  notice,
  onNotice,
  updates,
  freshIds,
}: FleetListProps) {
  const palette = usePalette();
  // Nothing loaded yet and the last try failed: say that, not "0 of 0".
  const unreachable = !!error && !updatedAt;
  // The headline climbs to its count rather than appearing at it.
  const shownOnline = useCountTo(onlineCount, 60);
  const offline = total - onlineCount;
  const current = FLEET_FILTERS.find((item) => item.key === filter)?.label ?? "All";
  const rows: Device[][] = [];
  for (let i = 0; i < devices.length; i += 2) rows.push(devices.slice(i, i + 2));

  return (
    <CardPage
      title="Fleet"
      subtitle={[
        venue?.name,
        updatedAt ? `Updated ${freshness(updatedAt)}` : null,
        attentionCount ? `${attentionCount} need attention` : null,
      ]
        .filter(Boolean)
        .join(" · ") || undefined}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      toolbar={
        <Stack.Toolbar placement="right">
          <Stack.Toolbar.Menu icon="line.3.horizontal.decrease" accessibilityLabel={`Filter: ${current}`}>
            {FLEET_FILTERS.map((item) => (
              <Stack.Toolbar.MenuAction
                key={item.key}
                isOn={item.key === filter}
                onPress={() => { if (item.key !== filter) { haptic("selection"); onFilterChange(item.key); } }}
              >
                {item.label}
              </Stack.Toolbar.MenuAction>
            ))}
          </Stack.Toolbar.Menu>
        </Stack.Toolbar>
      }
    >
      {notice ? (
        <Card tone="glass" spacing={8}>
          <M3Banner message={notice} onRetry={onNotice} actionLabel="Billing" />
        </Card>
      ) : null}
      {updates ? (
        <Card onPress={updates.onPress}>
          <CardRow>
            <IconBubble systemName="arrow.down.circle" emphasis size={40} />
            <VStack alignment="leading" spacing={2}>
              <CardTitle>{updates.title}</CardTitle>
              <CardCaption>{updates.meta}</CardCaption>
            </VStack>
            <Spacer />
            <Image systemName="chevron.right" modifiers={[foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
          </CardRow>
        </Card>
      ) : null}
      {/* The very first load, with nothing cached: the shape of the fleet. */}
      {loading && !devices.length && !unreachable ? <M3Skeleton variant="cards" /> : null}
      {unreachable || (loading && !devices.length) ? null : (
        <>
          <Card
                tone="glass"
                glassTint={headlineTint(palette.primary)}
                spacing={14}
                hostedBackdrop={
                  // Clipped to the card's corners; seen softened through its glass.
                  <View style={styles.starlight}>
                    <StarField total={total} online={onlineCount} />
                  </View>
                }
              >
            <CardRow>
              <VStack alignment="leading" spacing={2}>
                <CardCaption>Screens online</CardCaption>
                <BigValue value={String(shownOnline)} unit={`of ${total}`} size={52} />
              </VStack>
              <Spacer />
              <IconBubble systemName="dot.radiowaves.left.and.right" emphasis size={48} />
            </CardRow>
            {total > 0 ? <FleetTicks total={total} online={onlineCount} /> : null}
            <CardRow>
              <StatusPill
                color={offline > 0 ? palette.primary : ONLINE}
                label={total === 0 ? "Ready for your first screen" : offline > 0 ? `${offline} offline` : "All reporting"}
              />
              <Spacer />
              {filter !== "all" ? <CardCaption>{`Showing ${current.toLowerCase()}`}</CardCaption> : null}
            </CardRow>
          </Card>

          <NeedsAttention
            offline={devices.filter((device) => !device.online)}
            count={offline}
            lastSeen={lastSeen}
            onOpen={onSelect}
            onShowAll={() => onFilterChange("offline")}
          />

          <CardHeading title="Screens" count={devices.length} />

          {rows.map((row) => (
            <M3Appear
              key={row.map((device) => device.id).join("+")}
              // A screen just linked rises into its place; on the first load, the whole fleet does.
              animate={row.some((device) => freshIds?.includes(device.id))}
            >
              <CardPair>
                {row.map((device) => (
                  <ScreenCard
                    key={device.id}
                    device={device}
                    playlist={playlistName(device.playlist_id)}
                    delivery={deliveryLabel?.(device)}
                    seen={lastSeen(device.last_seen)}
                    onPress={() => onSelect(device.id)}
                  />
                ))}
                {/* Holds the half width, so a lone last card doesn't stretch across. */}
                {row.length === 1 ? (
                  <VStack modifiers={[frame({ maxWidth: FILL })]}>
                    <Spacer />
                  </VStack>
                ) : null}
              </CardPair>
            </M3Appear>
          ))}

        </>
      )}

      {unreachable ? (
        <M3Empty
          title="Can’t reach NEXIQ"
          icon={require("@/assets/icons/wifi_off.xml")}
          body="Your screens keep playing what they have. The fleet shows here once the connection is back."
        />
      ) : null}

      {!loading && !unreachable && devices.length === 0 ? (
        <M3Empty
          title={total === 0 ? "No screens yet" : `No ${current.toLowerCase()} screens`}
          icon={require("@/assets/icons/monitor.xml")}
          body={
            total === 0
              ? "Tap + to put a player on Wi-Fi and pair it with the code it shows."
              : "Change the filter to see the rest of the fleet."
          }
        />
      ) : null}
    </CardPage>
  );
}

/** "just now", "5 min ago" — how fresh the fleet picture is. */
function freshness(at: number): string {
  const minutes = Math.floor((Date.now() - at) / 60_000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min ago`;
  return `${Math.floor(minutes / 60)} h ago`;
}

// ── What needs attention ───────────────────────────────────

/**
 * The first thing to fix, as a strip under the hero card: one offline screen
 * opens straight to it, several open the offline filter.
 */
function NeedsAttention({
  offline,
  count,
  lastSeen,
  onOpen,
  onShowAll,
}: {
  offline: Device[];
  count: number;
  lastSeen: (iso: string | null) => string;
  onOpen: (id: string) => void;
  onShowAll: () => void;
}) {
  if (count === 0) return null;
  const only = count === 1 ? offline[0] : undefined;
  const title = only ? `${only.name || only.id} is offline` : `${count} screens are offline`;
  const detail = only
    ? `Last seen ${lastSeen(only.last_seen)} · check its power and Wi-Fi`
    : offline
        .slice(0, 3)
        .map((device) => device.name || device.id)
        .join(", ");
  return (
    <Card onPress={only ? () => onOpen(only.id) : onShowAll}>
      <CardRow>
        <IconBubble systemName="exclamationmark.triangle.fill" emphasis size={40} />
        <VStack alignment="leading" spacing={2}>
          <CardTitle>{title}</CardTitle>
          <CardCaption>{detail}</CardCaption>
        </VStack>
        <Spacer />
        <Image
          systemName="chevron.right"
          modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
        />
      </CardRow>
    </Card>
  );
}

// ── Screens ────────────────────────────────────────────────

function ScreenCard({
  device,
  playlist,
  delivery,
  seen,
  onPress,
}: {
  device: Device;
  playlist: string;
  delivery?: string;
  seen: string;
  onPress: () => void;
}) {
  const palette = usePalette();
  return (
    <Card onPress={onPress} spacing={8}>
      <CardRow>
        <IconBubble systemName={device.online ? "tv.fill" : "tv"} emphasis={device.online} size={40} />
        <Spacer />
        <Image
          systemName="arrow.up.right"
          modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
        />
      </CardRow>
      <VStack alignment="leading" spacing={2} modifiers={[padding({ top: 6 })]}>
        <CardTitle>{device.name || device.id}</CardTitle>
        <CardCaption>{[delivery, playlist].filter(Boolean).join(" · ")}</CardCaption>
      </VStack>
      <StatusPill
        color={device.online ? ONLINE : palette.onSurfaceVariant}
        label={device.online ? "Online" : seen}
      />
    </Card>
  );
}

/** One tick per screen, lit for the live ones — the fleet as a gauge. */
function FleetTicks({ total, online }: { total: number; online: number }) {
  const palette = usePalette();
  const count = Math.min(total, MAX_TICKS);
  // They light one by one, on opening and as screens come and go.
  const lit = useCountTo(Math.round((online / total) * count), 70);
  return (
    <HStack spacing={5} modifiers={[frame({ maxWidth: FILL, minHeight: 26, maxHeight: 26 })]}>
      {Array.from({ length: count }, (_, index) => (
        <Capsule
          key={index}
          modifiers={[
            foregroundStyle(index < lit ? palette.primary : { type: "hierarchical", style: "quaternary" }),
            frame({ maxWidth: FILL, minHeight: 26, maxHeight: 26 }),
          ]}
        />
      ))}
    </HStack>
  );
}

const styles = StyleSheet.create({
  // The card's continuous corners, so no star sits outside them.
  starlight: { flex: 1, borderRadius: 28, borderCurve: "continuous", overflow: "hidden" },
});
