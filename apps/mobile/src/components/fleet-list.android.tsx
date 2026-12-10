import { Column, FilterChip, Icon, Row, Text } from "@expo/ui/jetpack-compose";
import { fillMaxWidth, padding } from "@expo/ui/jetpack-compose/modifiers";
import type { Device } from "@/lib/api";
import { typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
import { VenueButton } from "@/components/venue-button";
import { M3Appear, M3Empty, M3Screen, M3Skeleton } from "@/components/m3";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardPair,
  CardRow,
  CardTitle,
  Grow,
  HalfFiller,
  IconBlob,
  StatusPill,
  stateColors,
  Ticks,
} from "@/components/m3/cards.android";
import { haptics } from "@/lib/haptics";
import { useCountTo } from "@/lib/count-to";
import { StarField } from "@/components/star-field";
import { FLEET_FILTERS, type FleetListProps } from "./fleet-list-types";

/** A tick per screen on the headline card — enough to read at a glance. */
const MAX_TICKS = 24;

/**
 * Fleet for Android, in the NEXIQ card language drawn in Material 3
 * Expressive: the headline card in the wallpaper's primary container with how
 * much of the fleet is live, what needs attention first, then every screen as
 * a card in a two-column grid. iOS draws the same layout in Liquid Glass
 * (`ios/fleet-list.tsx`).
 *
 * The Material large top app bar, pull-to-refresh and filter chips stay.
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
  noticeTitle,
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
  const rows: Device[][] = [];
  for (let i = 0; i < devices.length; i += 2) rows.push(devices.slice(i, i + 2));
  const ticks = Math.min(total, MAX_TICKS);

  return (
    <M3Screen
      leading={<VenueButton />}
      title="Fleet"
      subtitle={
        [
          venue?.name,
          updatedAt ? `Updated ${freshness(updatedAt)}` : null,
          attentionCount ? `${attentionCount} need attention` : null,
        ]
          .filter(Boolean)
          .join(" · ") || `${total} screen${total === 1 ? "" : "s"}`
      }
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
    >
      {updates ? (
        <Card tone="tonal" onPress={updates.onPress}>
          <CardRow>
            <IconBlob icon={require("@/assets/icons/system_update.xml")} shape="puffy" emphasis size={44} tone="tonal" />
            <Grow>
              <CardTitle tone="tonal">{updates.title}</CardTitle>
              <CardCaption tone="tonal">{updates.meta}</CardCaption>
            </Grow>
          </CardRow>
        </Card>
      ) : null}
      {/* Billing's notice leads the fleet's group: the whole card opens
          Billing, and it joins the hero card below as one connected piece. */}
      {notice ? (
        <Card tone="tonal" group="top" onPress={onNotice}>
          <CardRow>
            <IconBlob icon={require("@/assets/icons/credit_card.xml")} shape="puffy" emphasis size={44} tone="tonal" />
            <Grow>
              <CardTitle tone="tonal">{noticeTitle ?? "Billing"}</CardTitle>
              <CardCaption tone="tonal">{notice}</CardCaption>
            </Grow>
            {onNotice ? (
              <Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSecondaryContainer} />
            ) : null}
          </CardRow>
        </Card>
      ) : null}
      {/* The very first load, with nothing cached: the shape of the fleet. */}
      {loading && !devices.length && !unreachable ? <M3Skeleton variant="cards" /> : null}
      {unreachable || (loading && !devices.length) ? null : (
        <>
          <Card
            tone="hero"
            spacing={16}
            hostedBackdrop={<StarField total={total} online={onlineCount} />}
            // Connected to what needs attention, when something does.
            group={notice ? (offline > 0 ? "middle" : "bottom") : offline > 0 ? "top" : undefined}
          >
            <CardRow>
              <Grow>
                <CardCaption tone="hero">Screens online</CardCaption>
                <BigValue value={String(shownOnline)} unit={`of ${total}`} tone="hero" />
              </Grow>
              <IconBlob icon={require("@/assets/icons/sensors.xml")} shape="cookie" emphasis size={60} />
            </CardRow>
            {total > 0 ? <Ticks total={ticks} lit={Math.round((onlineCount / total) * ticks)} /> : null}
            <StatusPill
              tone="hero"
              color={offline > 0 ? palette.error : stateColors(palette).online}
              label={total === 0 ? "Ready for your first screen" : offline > 0 ? `${offline} offline` : "All reporting"}
            />
          </Card>

          <NeedsAttention
            offline={devices.filter((device) => !device.online)}
            count={offline}
            lastSeen={lastSeen}
            onOpen={onSelect}
            onShowAll={() => onFilterChange("offline")}
          />

          <CardHeading title="Screens" count={devices.length} />
          <Row modifiers={[fillMaxWidth(), padding(0, 0, 0, 8)]} horizontalArrangement={{ spacedBy: 8 }}>
            {FLEET_FILTERS.map((item) => (
              <FilterChip
                key={item.key}
                selected={filter === item.key}
                onClick={() => {
                  haptics.select();
                  onFilterChange(item.key);
                }}
                border={{ width: 1, color: filter === item.key ? "#00000000" : palette.outlineVariant }}
                colors={{
                  containerColor: palette.surfaceContainerLow,
                  labelColor: palette.onSurfaceVariant,
                  selectedContainerColor: palette.secondaryContainer,
                  selectedLabelColor: palette.onSecondaryContainer,
                }}
              >
                <FilterChip.Label>
                  <Text style={typeScale.labelLarge}>{item.label}</Text>
                </FilterChip.Label>
              </FilterChip>
            ))}
          </Row>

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
                {row.length === 1 ? <HalfFiller /> : null}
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
          title={total === 0 ? "No screens yet" : `No ${filter} screens`}
          icon={require("@/assets/icons/monitor.xml")}
          body={
            total === 0
              ? "Tap Setup to put a player on Wi-Fi and pair it with the code it shows."
              : "Change the filter to see the rest of the fleet."
          }
        />
      ) : null}
    </M3Screen>
  );
}

/** "just now", "5 min ago" — how fresh the fleet picture is. */
function freshness(at: number): string {
  const minutes = Math.floor((Date.now() - at) / 60_000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min ago`;
  return `${Math.floor(minutes / 60)} h ago`;
}

/**
 * The first thing to fix, as a tonal card under the headline: one offline
 * screen opens straight to it, several open the offline filter.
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
  const palette = usePalette();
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
    <>
      <Card tone="tonal" group="bottom" onPress={only ? () => onOpen(only.id) : onShowAll}>
        <CardRow>
          <IconBlob icon={require("@/assets/icons/warning.xml")} shape="burst" emphasis size={44} />
          <Grow>
            <CardTitle tone="tonal">{title}</CardTitle>
            <CardCaption tone="tonal" lines={2}>
              {detail}
            </CardCaption>
          </Grow>
          <Icon source={require("@/assets/icons/chevron_right.xml")} size={24} tint={palette.onSecondaryContainer} />
        </CardRow>
      </Card>
    </>
  );
}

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
    <Card half onPress={onPress} spacing={10}>
      <CardRow>
        <IconBlob
          icon={device.online ? require("@/assets/icons/monitor_fill.xml") : require("@/assets/icons/monitor.xml")}
          shape={device.online ? "cookie" : "circle"}
          emphasis={device.online}
          size={44}
        />
        <Grow />
        <Icon source={require("@/assets/icons/arrow_outward.xml")} size={20} tint={palette.onSurfaceVariant} />
      </CardRow>
      <Column verticalArrangement={{ spacedBy: 2 }}>
        <CardTitle>{device.name || device.id}</CardTitle>
        <CardCaption lines={1}>{[delivery, playlist].filter(Boolean).join(" · ")}</CardCaption>
      </Column>
      <StatusPill
        color={device.online ? stateColors(palette).online : stateColors(palette).offline}
        label={device.online ? "Online" : seen}
      />
    </Card>
  );
}
