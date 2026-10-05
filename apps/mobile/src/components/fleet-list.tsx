import { Pressable, StyleSheet, Text, View } from "react-native";
import { M3Banner, M3Empty, M3Row, M3Screen } from "@/components/m3";
import { typeScale } from "@/constants/m3";
import { palette } from "@/theme/material";
import { FLEET_FILTERS, type FleetListProps } from "./fleet-list-types";

/** Fleet list for platforms without the Jetpack Compose kit. */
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
  notice,
  onNotice,
  updates,
  updatedAt,
}: FleetListProps) {
  // Nothing loaded yet and the last try failed: say that, not "0 of 0".
  const unreachable = !!error && !updatedAt;
  return (
    <M3Screen
      title="Fleet"
      subtitle={[
        `${total} screen${total === 1 ? "" : "s"} · ${onlineCount} online · ${total - onlineCount} offline`,
        attentionCount ? `${attentionCount} need attention` : null,
      ]
        .filter(Boolean)
        .join(" · ")}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{
        message: error,
        actionLabel: "Retry",
        onAction: onRetry,
        onDismiss: onDismissError,
      }}
    >
      {notice ? <M3Banner message={notice} onRetry={onNotice} actionLabel="Billing" /> : null}
      {updates ? (
        <M3Row
          index={0}
          count={1}
          title={updates.title}
          meta={updates.meta}
          leadingIcon={require("@/assets/icons/system_update.xml")}
          onPress={updates.onPress}
        />
      ) : null}
      <View style={styles.chips}>
        {FLEET_FILTERS.map((item) => (
          <Pressable
            key={item.key}
            style={[
              styles.chip,
              filter === item.key
                ? { backgroundColor: palette.secondaryContainer }
                : { borderWidth: 1, borderColor: palette.outlineVariant },
            ]}
            onPress={() => onFilterChange(item.key)}
          >
            <Text
              style={[
                typeScale.labelLarge,
                {
                  color:
                    filter === item.key
                      ? palette.onSecondaryContainer
                      : palette.onSurfaceVariant,
                },
              ]}
            >
              {item.label}
            </Text>
          </Pressable>
        ))}
      </View>

      {devices.map((device, index) => (
        <M3Row
          key={device.id}
          index={index}
          count={devices.length}
          title={device.name || device.id}
          meta={[
            deliveryLabel?.(device),
            playlistName(device.playlist_id),
          ]
            .filter(Boolean)
            .join(" · ")}
          caption={`Last seen ${lastSeen(device.last_seen)}`}
          onPress={() => onSelect(device.id)}
          badge={{
            label: device.online ? "Online" : "Offline",
            tone: device.online ? "positive" : "neutral",
          }}
        />
      ))}

      {unreachable ? (
        <M3Empty
          title="Can’t reach NEXIQ"
          icon={require("@/assets/icons/wifi_off.xml")}
          body="Your screens keep playing what they have. The fleet shows here once the connection is back."
        />
      ) : null}

      {!loading && !unreachable && devices.length === 0 ? (
        <M3Empty
          title="No screens yet"
          icon={require("@/assets/icons/monitor.xml")}
          body="Provision a device over SoftAP, then pair it with the code from Setup."
        />
      ) : null}
    </M3Screen>
  );
}

const styles = StyleSheet.create({
  chips: { flexDirection: "row", gap: 8, marginBottom: 16 },
  chip: { paddingHorizontal: 16, paddingVertical: 8, borderRadius: 999 },
});
