import { Stack } from "expo-router";
import { Button, ContentUnavailableView, HStack, Menu, ProgressView, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, contentShape, shapes, disabled as disabledModifier, padding, font, foregroundStyle, frame } from "@expo/ui/swift-ui/modifiers";
import { M3ZonePreview } from "@/components/m3";
import { usePalette } from "@/theme/use-palette";
import type { LayoutContentMode, LayoutEditorViewProps } from "../layout-editor-view-types";
import type { FitMode } from "@/lib/api";
import { Card, CardCaption, CardHeading, CardPage } from "./surfaces";
import { FILL } from "./shared";

const MODES: { key: LayoutContentMode; label: string }[] = [
  { key: "playlist", label: "Playlist" },
  { key: "media", label: "Media" },
  { key: "widget", label: "Widget" },
];

const FITS: { key: FitMode; label: string }[] = [
  { key: "contain", label: "Contain" },
  { key: "cover", label: "Cover" },
  { key: "fill", label: "Stretch" },
];

export function LayoutEditorView(props: LayoutEditorViewProps) {
  if (props.loading) {
    return (
      <CardPage title="Layout">
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
          <ProgressView />
          <CardCaption>Loading layout…</CardCaption>
        </VStack>
      </CardPage>
    );
  }
  if (props.missing) {
    return (
      <CardPage title="Layout" snackbar={{ message: props.error || "Layout not found", actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}>
        <ContentUnavailableView title="Layout Not Found" systemImage="rectangle.split.2x1" description={props.error || "It may have been deleted."} />
        <Button label="Try Again" onPress={props.onRetry} modifiers={[buttonStyle("borderedProminent"), frame({ maxWidth: FILL, minHeight: 44 })]} />
      </CardPage>
    );
  }
  return (
    <CardPage
      title={props.title}
      subtitle={props.subtitle}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      sheet={props.sheet}
      toolbar={props.readOnly ? undefined : (
        <Stack.Toolbar placement="right">
          <Stack.Toolbar.Button icon="square.and.arrow.down" disabled={props.busy} accessibilityLabel="Save" onPress={props.onSave} />
        </Stack.Toolbar>
      )}
    >
      <Card spacing={10}>
        <CardCaption>Zones · tap one to edit it</CardCaption>
        <M3ZonePreview zones={props.zones} selectedId={props.selectedId ?? undefined} onSelect={(id) => props.onSelectZone(id)} captionFor={props.zoneCaption} />
      </Card>
      {props.selectedName ? (
        <Card spacing={4} inset={16}>
          <CardHeading title={props.selectedName} />
          <Menu modifiers={[disabledModifier(props.readOnly || props.busy)]} label={<Choice label="Shows" value={props.modeLabel} />}>
            {MODES.map((item) => (
              <Button key={item.key} label={item.label} onPress={props.readOnly ? undefined : () => props.onSetMode(item.key)} />
            ))}
          </Menu>
          <Menu modifiers={[disabledModifier(props.readOnly || props.busy)]} label={<Choice label="Fit" value={props.fitLabel} />}>
            {FITS.map((item) => (
              <Button key={item.key} label={item.label} onPress={props.readOnly ? undefined : () => props.onSetFit(item.key)} />
            ))}
          </Menu>
          <Button onPress={props.readOnly ? undefined : props.onPickContent} modifiers={[disabledModifier(props.readOnly || props.busy), buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 })]}>
            <Choice label={props.modeLabel} value={props.contentLabel || "Nothing chosen"} />
          </Button>
          {props.showUpload ? <Button label="Upload into this zone" onPress={props.onUpload} modifiers={[disabledModifier(props.readOnly || props.busy), buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 })]} /> : null}
        </Card>
      ) : null}
      {props.readOnly ? (
        <ContentUnavailableView title="Template" systemImage="lock" description="Duplicate this template from Layouts to edit its zone content." />
      ) : null}
      {props.busy ? <ProgressView /> : null}
    </CardPage>
  );
}

function Choice({ label, value }: { label: string; value: string }) {
  const palette = usePalette();
  return (
    <HStack spacing={8} modifiers={[frame({ maxWidth: FILL, minHeight: 44 }), padding({ vertical: 4 }), contentShape(shapes.rectangle())]}>
      <Text>{label}</Text>
      <Spacer />
      <Text modifiers={[font({ textStyle: "body" }), foregroundStyle(palette.onSurfaceVariant)]}>{value}</Text>
    </HStack>
  );
}
