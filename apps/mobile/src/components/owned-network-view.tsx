import { useState } from "react";
import {
  M3Button,
  M3Dialog,
  M3Row,
  M3Screen,
  M3Section,
} from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import type { useOwnedNetwork } from "@/lib/use-owned-network";

export type OwnedNetworkProps = ReturnType<typeof useOwnedNetwork> & {
  allowed: boolean;
  onBack: () => void;
};
export function OwnedNetworkView(p: OwnedNetworkProps) {
  const [confirm, setConfirm] = useState(false);
  return (
    <M3Screen
      title="Screen Wi-Fi"
      subtitle={p.name}
      onBack={p.onBack}
      busy={p.busy}
      snackbar={{ message: p.error, onDismiss: p.clearError }}
      dialog={
        <M3Dialog
          visible={confirm}
          title={`Change Wi-Fi on ${p.name}?`}
          message="The screen will leave its current network. This also opens a temporary management session on the TV. Keep your phone nearby until it finishes."
          confirmLabel="Approve and connect"
          onDismiss={() => setConfirm(false)}
          onConfirm={() => {
            setConfirm(false);
            void p.save();
          }}
        />
      }
    >
      <M3Section label="Nearby management" />
      <M3Row
        index={0}
        count={1}
        title={
          p.done
            ? "Wi-Fi changed"
            : p.connected
              ? "Connected by Bluetooth"
              : "Find this screen nearby"
        }
        meta={
          !p.allowed
            ? "An organization owner or admin must approve network changes."
            : p.done
              ? "Check the screen's network status to confirm cloud access."
              : "Bluetooth management must be enabled for this organization. Your phone needs internet to approve the change."
        }
      />
      {p.connected && !p.done ? (
        <>
          <M3Field label="Network name" onChangeText={p.setSSID} />
          <M3Field
            label="Password"
            keyboard="password"
            secure
            onChangeText={p.setPassword}
          />
          <M3Button
            title="Change Wi-Fi"
            disabled={p.busy || !p.ssid.trim()}
            onPress={() => setConfirm(true)}
          />
        </>
      ) : null}
      {!p.connected && p.allowed ? (
        <M3Button title="Find screen" disabled={p.busy} onPress={p.retry} />
      ) : null}
      <M3Button title={p.done ? "Done" : "Cancel"} onPress={p.onBack} />
    </M3Screen>
  );
}
