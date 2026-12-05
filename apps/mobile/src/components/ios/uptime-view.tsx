import { Button, ContentUnavailableView, Divider, ProgressView, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, font, frame } from "@expo/ui/swift-ui/modifiers";
import { Card, CardCaption, CardPage, CardRow, CardTitle, IconBubble } from "./surfaces";
import { FILL } from "./shared";
import type { UptimeViewProps } from "../uptime-view-types";

/** The full fleet, in the same grouped row Reports uses for the screens that need attention. */
export function UptimeView(props: UptimeViewProps) {
  return (
    <CardPage
      title="Screen uptime"
      subtitle="Last 24 hours · offline and lowest uptime first"
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      search={{ placeholder: "Find a screen", onChangeText: props.onQuery }}
    >
      {props.loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
          <ProgressView />
          <CardCaption>Loading uptime…</CardCaption>
        </VStack>
      ) : props.matches.length === 0 ? (
        <ContentUnavailableView
          title={props.query.trim() ? "No Matching Screens" : "No Uptime Yet"}
          systemImage="chart.bar"
          description={props.query.trim() ? "Try another screen name." : "Uptime appears when screens report to the cloud."}
        />
      ) : (
        <Card spacing={0} inset={4}>
          {props.matches.map((device, index) => (
            <VStack key={device.device_id} spacing={0}>
              {index > 0 ? <Divider /> : null}
              <Button onPress={() => props.onOpen(device.device_id)} modifiers={[buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 })]}>
                <CardRow interactive>
                  <IconBubble systemName={device.online === false ? "tv" : "tv.fill"} emphasis={device.online !== false} size={36} />
                  <VStack alignment="leading" spacing={2}>
                    <CardTitle>{device.name || device.device_id}</CardTitle>
                    <CardCaption>{`${device.online_hours}h of ${device.expected_hours}h`}</CardCaption>
                  </VStack>
                  <Spacer />
                  <Text modifiers={[font({ textStyle: "title3", weight: "semibold", design: "rounded" })]}>{`${device.uptime_pct}%`}</Text>
                </CardRow>
              </Button>
            </VStack>
          ))}
        </Card>
      )}
    </CardPage>
  );
}
