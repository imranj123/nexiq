import { Icon, Row, Text } from "@expo/ui/jetpack-compose";
import { fillMaxWidth } from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { palette } from "@/theme/material";
import { notesLines } from "@/lib/update-steps";
import { formatBytes } from "@/components/device-format";
import { M3Button, M3Empty, M3Screen, M3Skeleton } from "@/components/m3";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardRow,
  CardTitle,
  Grow,
  IconBlob,
  StatusPill,
  stateColors,
} from "@/components/m3/cards.android";
import type { DeviceUpdateViewProps } from "@/components/device-update-view-types";

/**
 * The update sheet for Android, in the card language of the screen's page:
 * the new version on the headline card, a callout while it installs or the
 * screen is offline, then what's new and what happens, with Update now
 * pinned at the bottom.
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
          <Card tone="hero" spacing={16} group={device ? "top" : undefined}>
            <CardRow>
              <Grow>
                <CardCaption tone="hero">NEXIQ OS</CardCaption>
                <BigValue value={update?.version || "—"} size={44} tone="hero" />
              </Grow>
              <IconBlob icon={require("@/assets/icons/check_circle.xml")} shape="burst" emphasis size={60} tone="hero" />
            </CardRow>
            <CardRow>
              <StatusPill tone="hero" color={stateColors().online} label="Up to date" />
            </CardRow>
            <CardCaption tone="hero">The newest version on this screen’s channel.</CardCaption>
          </Card>
        )}
        {device ? <HistoryCard onPress={onHistory} group="bottom" /> : null}
      </M3Screen>
    );
  }

  const notes = notesLines(rel.notes);
  const released = rel.ready_at ? new Date(rel.ready_at).toLocaleDateString() : undefined;
  const current = update.version || "its current version";
  const name = device.name || "This screen";
  const installing = update.in_progress;
  const facts = [released ? `Released ${released}` : undefined, rel.size ? formatBytes(rel.size) : undefined]
    .filter(Boolean)
    .join(" · ");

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
        installing ? undefined : (
          <>
            {device.online ? <M3Button title="Update now" onPress={onInstall} /> : null}
            {update.download_url ? (
              <M3Button
                title="Update from this phone"
                variant={device.online ? "outlined" : "filled"}
                onPress={onUpdateFromPhone}
              />
            ) : null}
          </>
        )
      }
    >
      {/* The version and what's happening to it are one card in two parts. */}
      <Card tone="hero" spacing={16} group={installing || !device.online ? "top" : undefined}>
        <CardRow>
          <Grow>
            <CardCaption tone="hero">NEXIQ OS</CardCaption>
            <BigValue value={rel.version} size={44} tone="hero" />
          </Grow>
          <IconBlob icon={require("@/assets/icons/system_update.xml")} shape="burst" emphasis size={60} tone="hero" />
        </CardRow>
        <CardRow>
          <StatusPill tone="hero" color={palette.primary} label={`From ${current}`} />
        </CardRow>
        {facts ? <CardCaption tone="hero">{facts}</CardCaption> : null}
      </Card>

      {installing ? (
        <Card tone="tonal" group="bottom">
          <CardRow>
            <IconBlob icon={require("@/assets/icons/system_update.xml")} shape="puffy" emphasis size={44} tone="tonal" />
            <Grow>
              <CardTitle tone="tonal">{`Installing ${installing.version}`}</CardTitle>
              <CardCaption tone="tonal">The screen’s page shows how far along it is.</CardCaption>
            </Grow>
          </CardRow>
        </Card>
      ) : device.online ? null : (
        <Card tone="tonal" group="bottom">
          <CardRow>
            <IconBlob icon={require("@/assets/icons/wifi_off.xml")} shape="cookie" size={44} tone="tonal" />
            <Grow>
              <CardTitle tone="tonal">{`${name} is offline`}</CardTitle>
              <CardCaption tone="tonal">
                Update now needs the cloud. Carry it from this phone, or wait until the screen is back.
              </CardCaption>
            </Grow>
          </CardRow>
        </Card>
      )}

      <CardHeading title="What’s new" />
      {/* One card per change, connected: a list that reads as one. */}
      {(notes.length ? notes : ["Improvements and fixes"]).map((line, index, all) => (
        <Card key={`${index}-${line}`} group={runGroup(index, all.length)}>
          <Row modifiers={[fillMaxWidth()]} verticalAlignment="top" horizontalArrangement={{ spacedBy: 12 }}>
            <Icon source={require("@/assets/icons/check_circle.xml")} size={20} tint={palette.primary} />
            <Grow>
              <Text style={typeScale.bodyLarge} color={palette.onSurface}>
                {line}
              </Text>
            </Grow>
          </Row>
        </Card>
      ))}

      <CardHeading title="What happens" />
      <Step
        group="top"
        icon={require("@/assets/icons/system_update.xml")}
        title="It downloads while the screen plays"
        body={rel.size ? `${formatBytes(rel.size)}, checked before it installs.` : "Checked before it installs."}
      />
      <Step
        group="middle"
        icon={require("@/assets/icons/restart_alt.xml")}
        title="The screen restarts once"
        body="About two minutes of nothing on the TV, in its update window if it has one."
      />
      <Step
        group="bottom"
        icon={require("@/assets/icons/history.xml")}
        title="It goes back if anything’s wrong"
        body={`If ${rel.version} doesn’t start properly, the screen returns to ${current} on its own.`}
      />

      <HistoryCard onPress={onHistory} />
    </M3Screen>
  );
}

function HistoryCard({ onPress, group }: { onPress: () => void; group?: "bottom" }) {
  return (
    <Card group={group} onPress={onPress}>
      <CardRow>
        <IconBlob icon={require("@/assets/icons/history.xml")} shape="cookie" size={44} />
        <Grow>
          <CardTitle>Update history</CardTitle>
          <CardCaption>Past updates and how they went</CardCaption>
        </Grow>
        <Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSurfaceVariant} />
      </CardRow>
    </Card>
  );
}

/** One step of what happens, a card in a connected run of three. */
function Step({ icon, title, body, group }: { icon: number; title: string; body: string; group: CardGroup }) {
  return (
    <Card group={group}>
      <CardRow>
        <IconBlob icon={icon} shape="cookie" size={40} />
        <Grow>
          <CardTitle>{title}</CardTitle>
          <CardCaption>{body}</CardCaption>
        </Grow>
      </CardRow>
    </Card>
  );
}

type CardGroup = "top" | "middle" | "bottom";

/** A card's place in a connected run of `count`; a run of one stands alone. */
function runGroup(index: number, count: number): CardGroup | undefined {
  if (count < 2) return undefined;
  return index === 0 ? "top" : index === count - 1 ? "bottom" : "middle";
}
