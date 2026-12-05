import { Alert } from "react-native";
import { Button } from "@expo/ui/swift-ui";
import { buttonStyle, disabled, frame } from "@expo/ui/swift-ui/modifiers";
import { M3Field } from "@/components/m3/fields";
import type { OwnedNetworkProps } from "../owned-network-view";
import { Card, CardCaption, CardPage, CardTitle } from "./surfaces";
import { FILL } from "./shared";

export function OwnedNetworkView(p: OwnedNetworkProps) {
  return (
    <CardPage
      title="Screen Wi-Fi"
      subtitle={p.name}
      snackbar={{ message: p.error, onDismiss: p.clearError }}
    >
      <Card spacing={12}>
        <CardTitle>
          {p.done
            ? "Wi-Fi Changed"
            : p.connected
              ? "Connected by Bluetooth"
              : "Find This Screen Nearby"}
        </CardTitle>
        <CardCaption>
          {!p.allowed
            ? "An organization owner or admin must approve network changes."
            : p.done
              ? "Check the screen's network status to confirm cloud access."
              : "Bluetooth management must be enabled for this organization. Your phone needs internet to approve the change."}
        </CardCaption>
        {p.connected && !p.done ? (
          <>
            <M3Field label="Network name" onChangeText={p.setSSID} />
            <M3Field
              label="Password"
              keyboard="password"
              secure
              onChangeText={p.setPassword}
            />
            <Button
              label={p.busy ? "Connecting…" : "Change Wi-Fi"}
              modifiers={[
                buttonStyle("borderedProminent"),
                disabled(p.busy || !p.ssid.trim()),
                frame({ maxWidth: FILL }),
              ]}
              onPress={() =>
                Alert.alert(
                  `Change Wi-Fi on ${p.name}?`,
                  "The screen will leave its current network. This also opens a temporary management session on the TV. Keep your phone nearby until it finishes.",
                  [
                    { text: "Cancel", style: "cancel" },
                    {
                      text: "Approve and Connect",
                      onPress: () => void p.save(),
                    },
                  ],
                )
              }
            />
          </>
        ) : null}
        {!p.connected && p.allowed ? (
          <Button
            label={p.busy ? "Finding Screen…" : "Find Screen"}
            onPress={p.retry}
            modifiers={[disabled(p.busy), buttonStyle("borderedProminent")]}
          />
        ) : null}
        <Button label={p.done ? "Done" : "Cancel"} onPress={p.onBack} />
      </Card>
    </CardPage>
  );
}
