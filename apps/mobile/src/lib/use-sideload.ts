import { useCallback, useEffect, useRef, useState } from "react";
import {
  authorizeSetupManagement,
  getDeviceUpdate,
  getScreenOtaStatus,
  getSetupInfo,
  LocalError,
  openSetupSession,
  type OSRelease,
} from "@/lib/api";
import {
  carryBundle,
  deviceSideloadIO,
  SideloadCancelled,
  type SideloadIO,
} from "@/lib/sideload";
import type { SetupLink } from "@/lib/use-pairing";
import {
  canJoin,
  joinSetupNetwork,
  leaveSetupNetwork,
} from "../../modules/nexiq-wifi";

/**
 * fetch: the phone downloads the update while it's online. connect: join the
 * screen's setup network and open a session with its PIN. sending: the
 * bundle goes over in chunks. installing: the screen checks and installs it.
 * done: it restarts into the new version.
 */
export type SideloadStep =
  "fetch" | "connect" | "sending" | "installing" | "done";

/** How often to ask the screen how its install is going. */
const STATUS_MS = 3000;
/** Status checks the screen may miss (it's restarting) before we call it done. */
const GONE_AFTER = 3;

function message(err: unknown, fallback: string): string {
  if (err instanceof LocalError && err.code === "wrong_pin")
    return "That PIN doesn't match the one on the screen.";
  if (err instanceof LocalError && err.code === "locked") {
    return `Too many wrong PINs. Try again in ${err.retryAfter ?? "a few"} seconds.`;
  }
  return err instanceof Error && err.message ? err.message : fallback;
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Updating a screen that can't reach the cloud, from the phone:
 *
 * 1. While online, download the release the cloud offers for the screen.
 * 2. Join its setup network (raised from the screen's own settings) and open
 *    a session with the PIN the TV shows. It must be the same screen.
 * 3. Carry the bundle over in chunks, resuming wherever the screen says it
 *    got to when the connection drops.
 * 4. Have it installed, and follow it until it restarts.
 */
export function useSideload(
  deviceId: string,
  io: SideloadIO = deviceSideloadIO,
) {
  const [step, setStep] = useState<SideloadStep>("fetch");
  const [release, setRelease] = useState<OSRelease | null>(null);
  const [link, setLinkState] = useState<SetupLink>({
    ssid: "",
    psk: "",
    pin: "",
  });
  const [sent, setSent] = useState(0);
  const [phase, setPhase] = useState("");
  const [servicePIN, setServicePIN] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const file = useRef("");
  const joined = useRef(false);
  const abort = useRef<AbortController | null>(null);

  const leave = useCallback(async () => {
    if (!joined.current) return;
    joined.current = false;
    await leaveSetupNetwork().catch(() => {});
  }, []);

  useEffect(
    () => () => {
      abort.current?.abort();
      void leave();
    },
    [leave],
  );

  const setLink = useCallback((patch: Partial<SetupLink>) => {
    setLinkState((current) => ({ ...current, ...patch }));
  }, []);

  /** Step 1: the bundle, while there is internet. */
  const fetchBundle = useCallback(async () => {
    setBusy(true);
    setError("");
    try {
      const update = await getDeviceUpdate(deviceId);
      const next = update.available;
      if (!next?.sha256 || !update.download_url) {
        setError("There's no update for this screen to carry.");
        return;
      }
      setRelease(next);
      file.current = await io.download(
        update.download_url,
        `${next.sha256}.raucb`,
      );
      setStep("connect");
    } catch (err) {
      setError(message(err, "Couldn't download the update."));
    } finally {
      setBusy(false);
    }
  }, [deviceId, io]);

  useEffect(() => {
    void fetchBundle();
  }, [fetchBundle]);

  /** Follows the install until the screen restarts (and drops its network). */
  const follow = useCallback(
    async (token: string, signal: AbortSignal) => {
      let missed = 0;
      while (!signal.aborted) {
        await sleep(STATUS_MS);
        try {
          const st = await getScreenOtaStatus(token);
          missed = 0;
          setPhase(st.phase);
          if (st.phase === "failed" || st.phase === "rolled_back") {
            setError(
              st.error
                ? `The screen couldn't install it (${st.error}).`
                : "The screen couldn't install it.",
            );
            setStep("connect");
            return;
          }
          if (
            st.phase === "reboot_pending" ||
            st.phase === "confirming" ||
            st.phase === "succeeded"
          )
            break;
        } catch {
          missed += 1;
          if (missed >= GONE_AFTER) break;
        }
      }
      setStep("done");
      await leave();
    },
    [leave],
  );

  /** Steps 2–4. */
  const start = useCallback(async () => {
    const { ssid, psk, pin } = link;
    if (!release?.sha256 || !file.current) return;
    if (!pin) {
      setError("Enter the PIN shown on the screen.");
      return;
    }
    setBusy(true);
    setError("");
    const ctl = new AbortController();
    abort.current = ctl;
    try {
      if (canJoin && ssid && psk && !joined.current) {
        await joinSetupNetwork(ssid, psk);
        joined.current = true;
      }
      const info = await getSetupInfo().catch(() => null);
      if (!info) {
        setError(
          "Can't reach the screen. Join its network (NEXIQ-XXXX, password on the TV) in Settings, then try again.",
        );
        return;
      }
      if (info.device_id !== deviceId) {
        setError(
          `That's ${info.name || "a different screen"}. Join the network of the screen you're updating.`,
        );
        return;
      }
      const { token } = await openSetupSession(pin);
      await authorizeSetupManagement(token, info, servicePIN);
      setServicePIN("");
      setStep("sending");
      setSent(0);
      const st = await carryBundle(
        token,
        file.current,
        {
          sha256: release.sha256,
          size: release.size,
          version: release.version,
        },
        { io, signal: ctl.signal, onProgress: (n) => setSent(n) },
      );
      setPhase(st.phase);
      setStep("installing");
      setBusy(false);
      await follow(token, ctl.signal);
    } catch (err) {
      if (err instanceof SideloadCancelled) return;
      setError(message(err, "The update didn't reach the screen."));
      setStep("connect");
    } finally {
      setBusy(false);
    }
  }, [deviceId, follow, io, link, release, servicePIN]);

  const cancel = useCallback(() => {
    abort.current?.abort();
    setBusy(false);
    setServicePIN("");
    setStep("connect");
    void leave();
  }, [leave]);

  return {
    servicePIN,
    setServicePIN,
    step,
    release,
    link,
    setLink,
    /** Bytes the screen has, while sending. */
    sent,
    /** The screen's install phase, while installing. */
    phase,
    busy,
    error,
    clearError: () => setError(""),
    retryFetch: fetchBundle,
    start,
    cancel,
  };
}
