import {
  M3Button,
  M3Empty,
  M3Loading,
  M3Meter,
  M3Row,
  M3Screen,
  M3Section,
} from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import { formatStorage } from "@/components/device-format";
import type { SideloadViewProps } from "./sideload-view-types";

const PHASES: Record<string, string> = {
  verifying: "Checking the update",
  installing: "Installing",
  reboot_pending: "Restarting",
};

export function SideloadView(props: SideloadViewProps) {
  const version = props.release?.version ?? "the update";
  const size = props.release
    ? formatStorage(Math.round(props.release.size / (1024 * 1024)))
    : "";
  return (
    <M3Screen
      title="Update from this phone"
      subtitle={
        props.release
          ? `${version} · ${size}`
          : "For a screen that can't reach the cloud"
      }
      onBack={props.onBack}
      busy={props.busy && props.step !== "sending"}
      snackbar={{
        message: props.error,
        actionLabel: props.step === "fetch" ? "Retry" : undefined,
        onAction: props.step === "fetch" ? props.onRetryFetch : undefined,
        onDismiss: props.onClearError,
      }}
    >
      {props.step === "fetch" ? (
        props.busy ? (
          <M3Loading label={`Downloading ${version} to this phone…`} />
        ) : (
          <M3Empty
            icon={require("@/assets/icons/system_update.xml")}
            title="The update isn't on this phone yet"
            body="Stay online while it downloads, then go to the screen."
          />
        )
      ) : null}
      {props.step === "connect" ? (
        <>
          <M3Row
            index={0}
            count={1}
            leadingIcon={require("@/assets/icons/install_mobile.xml")}
            title={`${version} is on this phone`}
            meta="At the screen, open its settings and choose Set Up Wi-Fi Again. It shows a network, a password and a PIN."
          />
          <M3Section label="The screen's network" />
          {props.canJoin ? (
            <>
              <M3Field
                label="Network (NEXIQ-…)"
                initialValue={props.link.ssid}
                onChangeText={(ssid) => props.setLink({ ssid })}
              />
              <M3Field
                label="Password"
                initialValue={props.link.psk}
                keyboard="password"
                secure
                onChangeText={(psk) => props.setLink({ psk })}
              />
            </>
          ) : (
            <M3Row
              index={0}
              count={1}
              title="Join it in Settings"
              meta="Then come back here."
            />
          )}
          <M3Field
            label="PIN"
            initialValue={props.link.pin}
            keyboard="number"
            onChangeText={(pin) => props.setLink({ pin: pin.trim() })}
            onSubmit={props.onStart}
          />
          <M3Field
            label="Service PIN (OS 1, optional when online)"
            initialValue={props.servicePIN}
            keyboard="number"
            secure
            onChangeText={props.onServicePIN}
          />
          <M3Button
            title="Send update"
            onPress={props.onStart}
            disabled={props.busy || !props.link.pin}
          />
        </>
      ) : null}
      {props.step === "sending" ? (
        <>
          <M3Meter
            label={`Sending ${version}`}
            pct={
              props.release?.size ? (props.sent / props.release.size) * 100 : 0
            }
          />
          <M3Row
            index={0}
            count={1}
            title="Keep the phone near the screen"
            meta="If the connection drops, it carries on from where it stopped."
          />
          <M3Button title="Stop" variant="outlined" onPress={props.onCancel} />
        </>
      ) : null}
      {props.step === "installing" ? (
        <M3Loading label={PHASES[props.phase] ?? "Installing"} />
      ) : null}
      {props.step === "done" ? (
        <>
          <M3Empty
            icon={require("@/assets/icons/system_update.xml")}
            title="The screen is restarting"
            body={`It starts ${version} and reconnects. If it doesn't start properly, it goes back to the version it had.`}
          />
          <M3Button title="Done" onPress={props.onBack} />
        </>
      ) : null}
    </M3Screen>
  );
}
