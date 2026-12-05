import { M3Button, M3ChipRow, M3Empty, M3Loading, M3Row, M3Screen, M3Section } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import type { UptimeViewProps } from "./uptime-view-types";

export function UptimeView(props: UptimeViewProps) {
  return (
    <M3Screen
      title="Screen uptime"
      subtitle="Last 24 hours · offline and lowest uptime first"
      onBack={props.onBack}
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      headerMode="filters"
      header={<M3Field label="Find a screen" initialValue={props.query} onChangeText={props.onQuery} />}
    >
      {props.loading ? <M3Loading label="Loading uptime…" /> : <>
        <M3Section label={`${props.matches.length} of ${props.total} screens`} />
        {!props.visible.length ? (
          <M3Empty title={props.query.trim() ? "No matching screens" : "No uptime yet"} body={props.query.trim() ? "Try another screen name." : "Uptime appears when screens report to the cloud."} />
        ) : props.visible.map((device, index) => (
          <M3Row
            key={device.device_id}
            index={index}
            count={props.visible.length}
            title={device.name || device.device_id}
            meta={`${device.uptime_pct}% uptime · ${device.online_hours}h of ${device.expected_hours}h`}
            badge={device.online === undefined ? undefined : { label: device.online ? "Online" : "Offline", tone: device.online ? "positive" : "warning" }}
            onPress={() => props.onOpen(device.device_id)}
          />
        ))}
        {props.pages > 1 ? <>
          <M3Section label={`Page ${props.page + 1} of ${props.pages}`} />
          <M3ChipRow>
            <M3Button title="Previous" variant="outlined" layout="inline" disabled={!props.page} onPress={() => props.onPage(props.page - 1)} />
            <M3Button title="Next" variant="outlined" layout="inline" disabled={props.page === props.pages - 1} onPress={() => props.onPage(props.page + 1)} />
          </M3ChipRow>
        </> : null}
      </>}
    </M3Screen>
  );
}
