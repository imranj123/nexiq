import { Button, ContentUnavailableView, Divider, HStack, Image, ProgressView, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, controlSize, disabled as disabledModifier, font, foregroundStyle, frame, padding, tint } from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";
import { describeUpdate, formatBytes } from "@/components/device-format";
import { notesLines } from "@/lib/update-steps";
import type { DeviceUpdateViewProps } from "../device-update-view-types";
import { BigValue, Card, CardCaption, CardHeading, CardPage, CardRow, CardTitle, IconBubble, OsMark } from "./surfaces";
import { FILL } from "./shared";

/** Software Update in the Home Updates shape: a status line, an orange Update, and one device card. */
export function DeviceUpdateView({
  loading,
  device,
  update,
  lastUpdate,
  checkedAt,
  error,
  refreshing,
  onRefresh,
  busy,
  onRetry,
  onDismissError,
  onInstall,
  onSideload,
  onHistory,
}: DeviceUpdateViewProps) {
  const palette = usePalette();
  if (loading) {
    return (
      <CardPage title="Software Update" onRefresh={onRefresh} refreshing={refreshing}>
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL }), padding({ top: 80 })]}>
          <ProgressView />
          <CardCaption>Checking for updates…</CardCaption>
        </VStack>
      </CardPage>
    );
  }
  if (!device || !update) {
    return (
      <CardPage title="Software Update">
        <ContentUnavailableView title="Can't Reach This Screen" systemImage="wifi.exclamationmark" description={error || "Couldn't load this screen's software"} />
        <Button label="Try Again" onPress={onRetry} modifiers={[buttonStyle("borderedProminent"), controlSize("large"), tint(palette.primary), frame({ maxWidth: FILL })]} />
      </CardPage>
    );
  }

  const software = describeUpdate(update, device.online, lastUpdate);
  const rel = update.available;
  const installing = update.in_progress;
  const notes = notesLines(rel?.notes);
  const name = device.name || "This screen";
  const released = rel?.ready_at ? new Date(rel.ready_at).toLocaleDateString() : undefined;
  const current = update.version || "its current version";
  const active = software?.steps?.find((step) => step.state === "active");
  const progress = active?.progress;

  return (
    <CardPage
      title="Software Update"
      subtitle={name}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Refresh", onAction: onRetry, onDismiss: onDismissError }}
    >
      <Card spacing={12}>
        <CardRow>
          <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
            <CardTitle>{software?.title ?? "Automatic updates unavailable"}</CardTitle>
            <CardCaption>{software?.caption ?? "This screen cannot install updates through the cloud."}</CardCaption>
          </VStack>
          {rel && !installing && device.online && update.can_update ? (
            <Button label={busy ? "Starting…" : "Update"} onPress={onInstall} modifiers={[buttonStyle("borderedProminent"), controlSize("large"), tint(palette.primary), disabledModifier(busy)]} />
          ) : null}
        </CardRow>
        <CardCaption>{refreshing ? "Checking for updates…" : checkedAt != null ? `Last checked ${new Date(checkedAt).toLocaleString()}` : "Not checked yet"}</CardCaption>
        {installing ? <ProgressView value={progress} modifiers={[tint(palette.primary)]} /> : null}
        {installing && !active ? <CardCaption>{installing.phase === "deferred" ? "Waiting for its install window. You can leave this page and check back anytime." : installing.phase === "offered" ? "Waiting for the screen to begin. You can leave this page and check back anytime." : "Waiting for the next update status from the screen."}</CardCaption> : null}
        {installing && active ? <CardCaption>{active.progress != null ? `${active.label} · ${Math.round(active.progress * 100)}%` : active.label}</CardCaption> : null}
      </Card>

      <Card spacing={12}>
        <CardRow>
          <OsMark />
          <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
            <CardTitle>NEXIQ OS</CardTitle>
            <CardCaption>{name}</CardCaption>
            <Text modifiers={[font({ textStyle: "footnote", design: "monospaced" }), foregroundStyle(palette.onSurfaceVariant)]}>{update.version || "Version not reported"}</Text>
          </VStack>
          {rel?.size ? <BigValue value={formatBytes(rel.size).split(" ")[0] ?? ""} unit={formatBytes(rel.size).split(" ")[1]} size={28} /> : null}
        </CardRow>
        {!device.online ? <CardCaption>{update.download_url && rel && !installing ? `${name} is offline. Carry the update from this phone, or wait until it reconnects.` : `${name} is offline. Software information reflects its last report.`}</CardCaption> : null}
        {device.online && rel && !update.can_update ? <CardCaption>{update.download_url ? "Cloud updates are unavailable. Carry the update from this phone instead." : "This screen cannot start updates through the cloud."}</CardCaption> : null}
      </Card>

      {rel && !installing ? (
        <>
          <CardHeading title="What's new" />
          <Card spacing={10}>
            <CardTitle>{`NEXIQ OS ${rel.version}`}</CardTitle>
            <CardCaption>{[released ? `Released ${released}` : undefined, rel.size ? formatBytes(rel.size) : undefined].filter(Boolean).join(" · ") || `NEXIQ OS ${rel.version}`}</CardCaption>
            <Divider />
            {(notes.length ? notes : ["Improvements and fixes"]).map((line, index) => (
              <HStack key={`${index}-${line}`} spacing={8}>
                <Image systemName="checkmark.circle.fill" modifiers={[font({ size: 16 }), foregroundStyle(palette.primary)]} />
                <Text modifiers={[font({ textStyle: "subheadline" }), frame({ maxWidth: FILL, alignment: "leading" })]}>{line}</Text>
              </HStack>
            ))}
            <Divider />
            <CardCaption>{rel.size ? `It downloads ${formatBytes(rel.size)} while the screen plays, then restarts once. If ${rel.version} doesn't start, the screen returns to ${current}.` : `It downloads while the screen plays, then restarts once. If ${rel.version} doesn't start, the screen returns to ${current}.`}</CardCaption>
          </Card>
        </>
      ) : null}

      {software?.outcome ? (
        <Card spacing={6}>
          <CardCaption>Last update</CardCaption>
          <CardTitle>{software.outcome.title}</CardTitle>
          <CardCaption>{[software.outcome.body, software.outcome.detail].filter(Boolean).join(" ")}</CardCaption>
        </Card>
      ) : null}

      {rel && update.download_url && !installing ? (
        <Button label="Update from this phone" onPress={onSideload} modifiers={[buttonStyle("bordered"), controlSize("large"), frame({ maxWidth: FILL }), disabledModifier(busy)]} />
      ) : null}

      <Card onPress={onHistory} spacing={0}>
        <CardRow interactive>
          <IconBubble systemName="clock.arrow.circlepath" size={36} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>Update history</CardTitle>
            <CardCaption>Previous versions and installation results</CardCaption>
          </VStack>
          <Spacer />
          <Image systemName="chevron.right" modifiers={[font({ size: 13, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
        </CardRow>
      </Card>
    </CardPage>
  );
}
