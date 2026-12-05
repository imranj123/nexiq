import { M3Button, M3Chip, M3ChipRow, M3Empty, M3Loading, M3PickerRow, M3Row, M3Screen, M3Section } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import type { MenuDetailViewProps } from "./menu-detail-view-types";

const STATUSES = [
  { id: "all", label: "All" },
  { id: "available", label: "Available" },
  { id: "sold", label: "Sold out" },
];

export function MenuDetailView(props: MenuDetailViewProps) {
  return (
    <M3Screen
      title={props.title}
      subtitle="Changes publish to screens showing this menu"
      onBack={props.onBack}
      headerMode="filters"
      header={<>
        <M3Field label="Search items" initialValue={props.query} onChangeText={props.onQuery} />
        <M3PickerRow label="Section" value={props.sectionLabel} onPress={props.onPickSection} />
        <M3ChipRow>
          {STATUSES.map((value) => (
            <M3Chip key={value.id} label={value.label} selected={props.status === value.id} onPress={() => props.onStatus(value.id)} />
          ))}
        </M3ChipRow>
      </>}
      sheet={props.sheet}
      busy={props.busy}
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      dialog={props.dialog}
    >
      {props.loading ? <M3Loading label="Loading menu…" /> : <>
        <M3Section label={`${props.matches.length} of ${props.total} items${props.busy ? " · Saving…" : " · Tap an item for actions"}`} />
        {props.visible.length === 0 ? (
          <M3Empty title={props.total ? "No matching items" : "No menu items yet"} body={props.total ? "Try another search, section, or availability filter." : "Add products to this menu in the admin app."} />
        ) : props.visible.map((row, index) => (
          <M3Row
            key={row.key}
            index={index}
            count={props.visible.length}
            title={row.name}
            meta={row.meta}
            caption={row.caption}
            badge={{ label: row.soldOut ? "Sold out" : "Available", tone: row.soldOut ? "warning" : "positive" }}
            onPress={props.busy ? undefined : () => props.onOpen(row.item)}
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
