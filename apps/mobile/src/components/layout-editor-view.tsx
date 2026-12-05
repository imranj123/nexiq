import { M3Banner, M3Button, M3Empty, M3Fab, M3Loading, M3PickerRow, M3Screen, M3Section, M3ZonePreview } from "@/components/m3";
import type { LayoutEditorViewProps } from "./layout-editor-view-types";

export function LayoutEditorView(props: LayoutEditorViewProps) {
  if (props.loading) {
    return (
      <M3Screen title="Layout" onBack={props.onBack}>
        <M3Loading label="Loading layout…" />
      </M3Screen>
    );
  }
  if (props.missing) {
    return (
      <M3Screen title="Layout" onBack={props.onBack}>
        <M3Banner message={props.error || "Layout not found"} onRetry={props.onRetry} />
      </M3Screen>
    );
  }
  return (
    <M3Screen
      title={props.title}
      subtitle={props.subtitle}
      onBack={props.onBack}
      busy={props.busy}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      sheet={props.sheet}
      fab={props.readOnly ? undefined : <M3Fab label="Save" icon={require("@/assets/icons/save.xml")} onPress={props.onSave} />}
    >
      <M3Section label="Zones · tap to edit" />
      <M3ZonePreview zones={props.zones} selectedId={props.selectedId ?? undefined} onSelect={props.onSelectZone} captionFor={props.zoneCaption} />
      {props.selectedName ? <>
        <M3Section label={`Zone · ${props.selectedName}`} />
        <M3PickerRow label="Shows" value={props.modeLabel} onPress={props.onPickMode} disabled={props.readOnly} index={0} count={3} />
        <M3PickerRow label="Fit" value={props.fitLabel} onPress={props.onPickFit} disabled={props.readOnly} index={1} count={3} />
        <M3PickerRow label={props.modeLabel} value={props.contentLabel} placeholder="Nothing chosen" onPress={props.onPickContent} disabled={props.readOnly} index={2} count={3} />
        {props.showUpload ? <M3Button title="Upload into this zone" variant="outlined" onPress={props.onUpload} /> : null}
      </> : null}
      {props.readOnly ? <M3Empty icon={require("@/assets/icons/encrypted.xml")} title="Template" body="Duplicate this template from Layouts to edit its zone content." /> : null}
    </M3Screen>
  );
}
