import { useEffect, useMemo, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import {
  M3Button,
  M3Dialog,
  M3Row,
  M3Screen,
  M3Section,
} from "@/components/m3";
import {
  approveDeviceManagement,
  getDevice,
  managementApprovalStatus,
  type Device,
} from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { parseManagementLink, takeManagementLink } from "@/lib/management-link";
import { usePaletteRevision } from "@/theme/palette-revision";

export default function ManageScreen() {
  usePaletteRevision();
  const router = useRouter();
  const params = useLocalSearchParams();
  const { me, stage } = useAuth();
  const link = useMemo(
    () => parseManagementLink(params),
    [params.device, params.nonce],
  );
  const generation = useRef(0);
  const [device, setDevice] = useState<Device | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [approved, setApproved] = useState(false);
  const [error, setError] = useState("");
  const [pending, setPending] = useState<{ id: string; until: number } | null>(
    null,
  );
  const allowed = me?.role === "owner" || me?.role === "admin";
  useEffect(() => {
    ++generation.current;
    if (stage !== "signed-in") return;
    takeManagementLink();
    setDevice(null);
    setApproved(false);
    setPending(null);
    setConfirm(false);
    setError("");
    setBusy(false);
    if (!link) return;
    let active = true;
    getDevice(link.device)
      .then((value) => {
        if (active) setDevice(value);
      })
      .catch((err) => {
        if (active)
          setError(
            err instanceof Error ? err.message : "Couldn't load this screen.",
          );
      });
    return () => {
      active = false;
    };
  }, [link, stage]);
  useEffect(() => {
    if (!pending || !link) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const result = await managementApprovalStatus(
          link.device,
          pending.id,
          controller.signal,
        );
        if (controller.signal.aborted) return;
        if (result?.status === "succeeded") {
          setApproved(true);
          setPending(null);
          return;
        }
        if (
          result &&
          ["failed", "expired", "unsupported"].includes(result.status)
        ) {
          setError(
            "The screen could not accept approval. Check its software and scan a fresh code.",
          );
          setPending(null);
          return;
        }
        if (Date.now() >= pending.until) {
          setError("Approval timed out. Scan a fresh code on the TV.");
          setPending(null);
          return;
        }
        timer = setTimeout(() => void poll(), 1500);
      } catch (err) {
        if (!controller.signal.aborted) {
          setError(
            err instanceof Error ? err.message : "Couldn't confirm approval.",
          );
          setPending(null);
        }
      }
    };
    void poll();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [pending, link]);
  async function approve() {
    if (!link || !allowed || !device) return;
    const current = generation.current;
    setBusy(true);
    setError("");
    try {
      const result = await approveDeviceManagement(link.device, link.nonce);
      if (generation.current !== current) return;
      setPending({
        id: result.command_id,
        until: Date.parse(result.expires_at),
      });
    } catch (err) {
      if (generation.current !== current) return;
      setError(
        err instanceof Error ? err.message : "Couldn't approve management.",
      );
    } finally {
      if (generation.current === current) setBusy(false);
    }
  }
  return (
    <M3Screen
      title="Screen Management"
      onBack={router.back}
      busy={busy || !!pending}
      snackbar={{ message: error, onDismiss: () => setError("") }}
      dialog={
        <M3Dialog
          visible={confirm}
          title={`Unlock ${device?.name || "this screen"}?`}
          message="Anyone using this TV's remote can change settings, install updates and restart the device during this management session."
          confirmLabel="Unlock management"
          onConfirm={() => {
            setConfirm(false);
            void approve();
          }}
          onDismiss={() => setConfirm(false)}
        />
      }
    >
      <M3Section label={device?.name || "Scanned screen"} />
      <M3Row
        index={0}
        count={2}
        title={
          approved
            ? "Management unlocked"
            : pending
              ? "Waiting for the screen"
              : "Approve management access"
        }
        meta={
          !link
            ? "This code is invalid. Scan a fresh management code on the TV."
            : !allowed
              ? "An organization owner or admin must approve this request."
              : approved
                ? "Return to the TV. You can configure its offline service PIN in Settings › System › Management."
                : "Check the screen name, then approve only if you want to allow management at this TV."
        }
      />
      <M3Row
        index={1}
        count={2}
        title="Temporary access"
        meta="The session locks after five idle minutes or fifteen minutes total. You can lock it sooner from the TV."
      />
      {!approved && (
        <M3Button
          title="Unlock management"
          disabled={!allowed || !device || !link || busy || !!pending}
          loading={busy}
          onPress={() => setConfirm(true)}
        />
      )}
      <M3Button
        title={approved ? "Done" : pending ? "Close" : "Cancel"}
        variant="outlined"
        onPress={router.back}
      />
    </M3Screen>
  );
}
