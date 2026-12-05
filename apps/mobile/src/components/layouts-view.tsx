import { M3Button, M3ChipRow, M3Empty, M3Fab, M3Loading, M3Row, M3Screen, M3Section, M3Segmented, M3ZonePreview } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import type { LayoutsViewProps } from "./layouts-view-types";

export function LayoutsView(props: LayoutsViewProps) {
  return (
    <M3Screen
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      title="Layouts"
      subtitle="Choose a layout or start from a template"
      headerMode="filters"
      header={<>
        <M3Segmented options={[{ id: "mine", label: `My layouts (${props.customCount})` }, { id: "templates", label: `Templates (${props.templateCount})` }]} value={props.tab} onChange={props.onTab} />
        <M3Field label="Search layouts" initialValue={props.query} onChangeText={props.onQuery} />
      </>}
      onBack={props.onBack}
      busy={props.busy}
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      sheet={props.sheet}
      fab={<M3Fab label="New layout" icon={require("@/assets/icons/add.xml")} onPress={props.onNew} />}
    >
      {props.loading ? <M3Loading label="Loading layouts…" /> : <>
        <M3Section label={`${props.matches.length} ${props.isTemplate ? "templates" : "layouts"}${props.query.trim() ? " found" : ""}`} />
        {props.matches.length === 0 ? <M3Empty icon={require("@/assets/icons/dashboard.xml")} title={props.query.trim() ? "No matching layouts" : props.isTemplate ? "No templates" : "No layouts yet"} body={props.query.trim() ? "Try another name or template type." : "Use New layout to create a blank layout or start from a template."} /> : props.visible.map((layout, index) => (
          <M3Row
            key={layout.id}
            index={index}
            count={props.visible.length}
            title={layout.name}
            meta={`${(layout.zones || []).length} zones · ${layout.template}`}
            caption={props.isTemplate ? "Tap to start from this template" : undefined}
            media={props.isTemplate ? <M3ZonePreview zones={layout.zones || []} height={100} /> : undefined}
            onPress={() => { if (!props.busy) props.onOpen(layout); }}
          />
        ))}
        {props.pages > 1 ? <>
          <M3Section label={`Page ${props.page + 1} of ${props.pages}`} />
          <M3ChipRow>
            <M3Button title="Previous" variant="outlined" layout="inline" disabled={props.page === 0} onPress={() => props.onPage(props.page - 1)} />
            <M3Button title="Next" variant="outlined" layout="inline" disabled={props.page === props.pages - 1} onPress={() => props.onPage(props.page + 1)} />
          </M3ChipRow>
        </> : null}
      </>}
    </M3Screen>
  );
}
