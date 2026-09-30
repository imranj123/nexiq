import { useLocalSearchParams, useRouter } from "expo-router";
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
import { useSideload } from "@/lib/use-sideload";
import { canJoin } from "../../../../modules/nexiq-wifi";

const PHASES: Record<string, string> = {
  verifying: "Checking the update",
  installing: "Installing",
  reboot_pending: "Restarting",
};

/**
 * Updating a screen that can't reach the cloud: the phone downloads the
 * update now and carries it over the screen's setup network. Built from the
 * kit alone, so every platform draws it in its own idiom.
 */
export default function SideloadScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const s = useSideload(id ?? "");
  const version = s.release?.version ?? "the update";
  const size = s.release ? formatStorage(Math.round(s.release.size / (1024 * 1024))) : "";

  return (
    <M3Screen
      title="Update from this phone"
      subtitle={s.release ? `${version} · ${size}` : "For a screen that can't reach the cloud"}
      onBack={router.back}
      busy={s.busy && s.step !== "sending"}
      snackbar={{
        message: s.error,
        actionLabel: s.step === "fetch" ? "Retry" : undefined,
        onAction: s.step === "fetch" ? () => void s.retryFetch() : undefined,
        onDismiss: s.clearError,
      }}
    >
      {s.step === "fetch" ? (
        s.busy ? (
          <M3Loading label={`Downloading ${version} to this phone…`} />
        ) : (
          <M3Empty
            icon={require("@/assets/icons/system_update.xml")}
            title="The update isn't on this phone yet"
            body="Stay online while it downloads, then go to the screen."
          />
        )
      ) : null}

      {s.step === "connect" ? (
        <>
          <M3Row
            index={0}
            count={1}
            leadingIcon={require("@/assets/icons/install_mobile.xml")}
            title={`${version} is on this phone`}
            meta="At the screen, open its settings and choose Set Up Wi-Fi Again. It shows a network, a password and a PIN."
          />
          <M3Section label="The screen's network" />
          {canJoin ? (
            <>
              <M3Field label="Network (NEXIQ-…)" initialValue={s.link.ssid} onChangeText={(ssid) => s.setLink({ ssid })} />
              <M3Field
                label="Password"
                initialValue={s.link.psk}
                keyboard="password"
                secure
                onChangeText={(psk) => s.setLink({ psk })}
              />
            </>
          ) : (
            <M3Row index={0} count={1} title="Join it in Settings" meta="Then come back here." />
          )}
          <M3Field
            label="PIN"
            initialValue={s.link.pin}
            keyboard="number"
            onChangeText={(pin) => s.setLink({ pin: pin.trim() })}
            onSubmit={() => void s.start()}
          />
          <M3Button title="Send update" onPress={() => void s.start()} disabled={s.busy || !s.link.pin} />
        </>
      ) : null}

      {s.step === "sending" ? (
        <>
          <M3Meter
            label={`Sending ${version}`}
            pct={s.release?.size ? (s.sent / s.release.size) * 100 : 0}
          />
          <M3Row
            index={0}
            count={1}
            title="Keep the phone near the screen"
            meta="If the connection drops, it carries on from where it stopped."
          />
          <M3Button title="Stop" variant="outlined" onPress={s.cancel} />
        </>
      ) : null}

      {s.step === "installing" ? <M3Loading label={PHASES[s.phase] ?? "Installing"} /> : null}

      {s.step === "done" ? (
        <>
          <M3Empty
            icon={require("@/assets/icons/system_update.xml")}
            title="The screen is restarting"
            body={`It starts ${version} and reconnects. If it doesn't start properly, it goes back to the version it had.`}
          />
          <M3Button title="Done" onPress={router.back} />
        </>
      ) : null}
    </M3Screen>
  );
}
