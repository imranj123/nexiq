import { useCallback, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import {
  M3Banner,
  M3Button,
  M3Dialog,
  M3Picker,
  M3PickerRow,
  M3Row,
  M3Screen,
  M3Section,
  M3Skeleton,
} from "@/components/m3";
import {
  controlDeviceDisplay,
  getDevice,
  managementApprovalStatus,
  requestDeviceRecovery,
  type Device,
} from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useLiveRefresh } from "@/lib/live-refresh";
import { os1Status } from "@/lib/os1-status";

type Operation = Parameters<typeof controlDeviceDisplay>[1];
export default function DeviceSystem() {
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const { me } = useAuth();
  const owner = me?.role === "owner" || me?.role === "admin";
  const [device, setDevice] = useState<Device>();
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [picker, setPicker] = useState("");
  const [confirm, setConfirm] = useState<Operation | "recovery" | "reset">();
  const pending = useRef<{ id: string; until: number } | null>(null);
  const sending = useRef(false);
  const load = useCallback(async () => {
    try {
      setDevice(await getDevice(id));
      if (pending.current) {
        const request = pending.current;
        const result = await managementApprovalStatus(id, request.id);
        if (
          ["failed", "expired", "unsupported"].includes(result?.status ?? "")
        ) {
          pending.current = null;
          setError(
            "The display could not perform this request. Unlock management on the TV and check its software.",
          );
        } else if (
          result?.status === "accepted" ||
          result?.status === "succeeded"
        ) {
          pending.current = null;
          setMessage(
            "Request received by the display. Check its reported state below.",
          );
        } else if (Date.now() > request.until) {
          pending.current = null;
          setError(
            "No device confirmation. Check the display before trying again.",
          );
        }
      }
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Couldn’t read the display.",
      );
    }
  }, [id]);
  useLiveRefresh(load, 1000);
  const state = device ? os1Status(device) : null;
  const enabled =
    owner && !!device?.online && state?.unlocked === true && !busy;
  const primary = state?.outputs.find((output) => output.primary);
  const multipleDisplays =
    (state?.outputs.filter((output) => output.connected).length ?? 0) > 1;
  const selected = state?.outputs.find((output) => output.port === picker);
  async function run(operation: Operation | "recovery" | "reset") {
    if (!enabled || sending.current) return;
    sending.current = true;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const request =
        typeof operation === "string"
          ? await requestDeviceRecovery(id, operation === "reset")
          : await controlDeviceDisplay(id, operation);
      pending.current = { id: request.id, until: Date.now() + 20000 };
      setMessage("Waiting for the display…");
      await load();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Couldn’t send the request.",
      );
    } finally {
      sending.current = false;
      setBusy(false);
    }
  }
  return (
    <M3Screen
      title="Display & recovery"
      subtitle={device?.name}
      onBack={router.back}
      busy={busy}
      snackbar={
        error || message
          ? {
              message: error || message,
              onDismiss: () => {
                setError("");
                setMessage("");
              },
            }
          : undefined
      }
      sheet={
        <M3Picker
          visible={!!picker}
          title={`Test mode · ${picker}`}
          value={selected?.mode ?? null}
          options={(selected?.modes ?? []).map((mode) => ({
            id: mode,
            label: mode,
          }))}
          onDismiss={() => setPicker("")}
          onChange={(mode) => {
            const output = picker;
            setPicker("");
            if (mode) setConfirm({ action: "test", output, mode });
          }}
        />
      }
      dialog={
        <M3Dialog
          visible={!!confirm}
          title={
            confirm === "reset"
              ? "Request factory reset?"
              : confirm === "recovery"
                ? "Restart into recovery?"
                : "Change the display?"
          }
          message={
            confirm === "reset"
              ? "The display will restart into recovery and ask for a separate physical confirmation before erasing identity, Wi-Fi and saved content."
              : confirm === "recovery"
                ? "Playback stops while signed recovery starts. Identity and content are preserved."
                : "Watch the display. A tested mode restores automatically after 15 seconds unless you confirm it. Playback changes may interrupt the other output."
          }
          confirmLabel={
            confirm === "reset"
              ? "Request reset"
              : confirm === "recovery"
                ? "Enter recovery"
                : "Continue"
          }
          onConfirm={() => {
            const action = confirm;
            setConfirm(undefined);
            if (action) void run(action);
          }}
          onDismiss={() => setConfirm(undefined)}
        />
      }
    >
      {!device ? (
        error ? (
          <M3Banner message={error} onRetry={() => void load()} />
        ) : (
          <M3Skeleton variant="detail" />
        )
      ) : (
        <>
          <M3Section label="Management" />
          <M3Row
            index={0}
            count={1}
            title={
              state?.unlocked ? "Management unlocked" : "Management locked"
            }
            meta={
              state?.unlocked
                ? "Changes are checked again by the device."
                : "On the TV, open Settings → Unlock management and approve its code with this app."
            }
          />
          <M3Section label="Physical outputs" />
          {state?.outputs.length ? (
            state.outputs.map((output, index) => (
              <M3PickerRow
                key={output.port}
                index={index}
                count={state.outputs.length}
                label={`${output.port}${output.primary ? " · primary" : ""}`}
                value={
                  output.connected ? output.mode || "Connected" : "Disconnected"
                }
                disabled={
                  !enabled ||
                  !output.connected ||
                  !output.primary ||
                  !output.control ||
                  primary?.state === "testing"
                }
                onPress={() => setPicker(output.port)}
              />
            ))
          ) : (
            <M3Row
              index={0}
              count={1}
              title="No live output inventory"
              meta="Update the display software or wait for it to reconnect."
            />
          )}
          {!primary?.control && (
            <M3Row
              index={0}
              count={1}
              title="Mode testing needs updated firmware"
              meta="This device has not reported support for phone-controlled mode changes."
            />
          )}
          {primary?.state === "testing" && (
            <>
              <M3Row
                index={0}
                count={1}
                title={`Keep this picture? · ${primary.seconds} s`}
                meta="The device restores the previous mode automatically if confirmation does not arrive in time."
              />
              <M3Button
                title="Keep mode"
                disabled={!enabled || primary.seconds <= 0}
                onPress={() =>
                  void run({ action: "keep", trial_id: primary.trial })
                }
              />
              <M3Button
                title="Restore previous mode"
                variant="outlined"
                disabled={!enabled}
                onPress={() =>
                  void run({ action: "revert", trial_id: primary.trial })
                }
              />
            </>
          )}
          {primary &&
            ["kept", "restored", "failed"].includes(primary.state) && (
              <M3Row
                index={0}
                count={1}
                title={
                  primary.state === "kept"
                    ? "Mode confirmed until restart"
                    : primary.state === "restored"
                      ? "Previous mode restored"
                      : "Mode could not be applied"
                }
              />
            )}
          <M3Row
            index={0}
            count={1}
            title={`Playback mode: ${primary?.playback ?? "Not reported"}`}
            meta={
              multipleDisplays
                ? "Independent playback follows each HDMI content assignment on the device page. Clear secondary assignments before choosing mirrored playback."
                : "This device currently reports one connected HDMI output."
            }
          />
          {primary?.control && multipleDisplays && (
            <>
              <M3Button
                title="Mirror connected displays"
                disabled={
                  !enabled ||
                  Object.keys(device.output_assignments ?? {}).length > 0
                }
                onPress={() => setConfirm({ action: "mirror" })}
              />
              <M3Button
                title="Use primary display only"
                variant="outlined"
                disabled={
                  !enabled ||
                  Object.keys(device.output_assignments ?? {}).length > 0
                }
                onPress={() => setConfirm({ action: "single" })}
              />
            </>
          )}
          <M3Section label="Recovery" />
          <M3Row
            index={0}
            count={1}
            title={
              state?.power
                ? `Device state: ${state.power}`
                : "Recovery preserves display data"
            }
            meta="After restarting, reconnect nearby if recovery needs Wi-Fi. Software installation progress appears in Software Update."
          />
          <M3Button
            title="Enter signed recovery"
            disabled={!enabled || !state?.recovery}
            onPress={() => setConfirm("recovery")}
          />
          <M3Button
            title="Request factory reset"
            variant="error"
            disabled={!enabled || !state?.reset}
            onPress={() => setConfirm("reset")}
          />
          <M3Button
            title="Software update & repair progress"
            variant="outlined"
            onPress={() => router.push(`/(app)/device-update/${id}` as never)}
          />
          <M3Section label="OS 0 upgrade" />
          <M3Row
            index={0}
            count={1}
            title={`Installed OS: ${String(device.versions?.os ?? "Not reported")}`}
            meta="Software Update checks the real board compatibility and available signed releases. Only install an OS 1 migration release approved for this device; a normal SD reflash erases its data."
          />
          <M3Button
            title="Check compatible software"
            variant="outlined"
            onPress={() => router.push(`/(app)/device-update/${id}` as never)}
          />
        </>
      )}
    </M3Screen>
  );
}
