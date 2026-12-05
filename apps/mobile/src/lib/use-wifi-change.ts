import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, changeDeviceWifi, getDevice, sealingKey, type Device, type WifiNetwork } from "@/lib/api";
import { authorizeBleManagement } from "@/lib/ble/management";
import { findOwnedScreen } from "@/lib/ble/owner";
import { ensureBluetooth } from "@/lib/ble/permissions";
import { randomBytes } from "@/lib/ble/radio";
import { SEAL_RANDOM, sealWifi } from "@/lib/ble/seal";
import { BleError, type Session, type WifiEvent } from "@/lib/ble/session";
import { deviceHealth } from "@/components/device-format";

/**
 * finding: looking for the screen over Bluetooth. networks: the networks
 * the screen sees (Bluetooth). manual: typing a network for the cloud to
 * pass on (the screen is online but not close). unreachable: neither.
 * switching: the screen is moving. done / failed: how it ended.
 */
export type WifiChangeStep = "finding" | "networks" | "manual" | "unreachable" | "switching" | "done" | "failed";

/** How a change ended. */
export interface WifiOutcome {
  ssid: string;
  /** Why it failed (join_failed, no_internet, timeout). */
  error?: string;
  /** The network it went back to; "" for its setup network; undefined when unknown. */
  restored?: string;
}

/** How long to follow a change through the cloud, and how often. */
export const FOLLOW_MS = 90_000;
const POLL_MS = 3_000;
/** A dropped link gets one more try after this long. */
const RECONNECT_MS = 3_000;

function message(err: unknown, fallback: string): string {
  if (err instanceof BleError || err instanceof ApiError) return err.message || fallback;
  return err instanceof Error && err.message && !err.message.startsWith("ble:") ? err.message : fallback;
}

/** What the screen said went wrong, in words. */
export function wifiFailure(o: WifiOutcome): string {
  const why =
    o.error === "no_internet"
      ? `${o.ssid} joined, but the screen couldn't reach the internet through it.`
      : o.error === "timeout"
        ? `The screen didn't finish joining ${o.ssid} in time.`
        : `The screen couldn't join ${o.ssid}. Check the password.`;
  const back =
    o.restored === undefined
      ? ""
      : o.restored
        ? ` It's back on ${o.restored}.`
        : " It couldn't get back to its old network either, so it's showing its setup screen.";
  return why + back;
}

/**
 * Changing a screen's Wi-Fi (P14). Over Bluetooth when the phone is close:
 * the screen lists the networks it sees, and reports the change as it goes.
 * Through the cloud when the screen is online but not close: the person types
 * the network, and the password is sealed to the screen so the cloud can't
 * read it. Either way the screen tries the new network beside the old one
 * and goes back if it can't reach the internet (protocol/ble-setup.md).
 *
 * Changing Wi-Fi needs an admin; the cloud refuses anyone else.
 */
export function useWifiChange(device: Device | null) {
  const [step, setStep] = useState<WifiChangeStep>("finding");
  const [networks, setNetworks] = useState<WifiNetwork[]>([]);
  const [scanning, setScanning] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [outcome, setOutcome] = useState<WifiOutcome | null>(null);
  const [target, setTarget] = useState("");
  const session = useRef<Session | null>(null);
  // Read by handlers that outlive the render they were made in.
  const deviceRef = useRef(device);
  const stepRef = useRef(step);
  useEffect(() => {
    deviceRef.current = device;
  }, [device]);
  useEffect(() => {
    stepRef.current = step;
  }, [step]);
  const alive = useRef(true);
  const timers = useRef<ReturnType<typeof setTimeout>[]>([]);
  const abort = useRef<AbortController | null>(null);

  const later = (fn: () => void, ms: number) => {
    timers.current.push(setTimeout(fn, ms));
  };

  const end = useCallback(() => {
    abort.current?.abort();
    abort.current = null;
    const s = session.current;
    session.current = null;
    s?.close();
  }, []);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      timers.current.forEach(clearTimeout);
      end();
    };
  }, [end]);

  const finish = useCallback(
    (o: WifiOutcome, ok: boolean) => {
      if (!alive.current || (stepRef.current !== "switching" && stepRef.current !== "networks")) return;
      timers.current.forEach(clearTimeout);
      timers.current = [];
      end();
      setOutcome(o);
      setStep(ok ? "done" : "failed");
    },
    [end],
  );

  /** Follows the change in the screen's telemetry, once it's back online. */
  const follow = useCallback(
    (ssid: string, since: number) => {
      const id = deviceRef.current?.id;
      if (!id) return;
      const until = Date.now() + FOLLOW_MS;
      const poll = async () => {
        if (!alive.current || stepRef.current !== "switching") return;
        try {
          const d = await getDevice(id);
          const h = deviceHealth(d.telemetry);
          const c = h.wifiChange;
          // A second's slack: the screen's clock and the phone's.
          if (c && c.ssid === ssid && c.at >= since - 1000 && (c.state === "joined" || c.state === "failed")) {
            finish({ ssid, error: c.error, restored: c.restored }, c.state === "joined");
            return;
          }
          if (!c && d.online && h.ssid === ssid) {
            finish({ ssid }, true);
            return;
          }
        } catch {
          // A blip: keep following.
        }
        if (Date.now() >= until) {
          finish({ ssid, error: "timeout" }, false);
          return;
        }
        later(() => void poll(), POLL_MS);
      };
      later(() => void poll(), POLL_MS);
    },
    [finish],
  );

  /** Ends the change of `ssid` when the session's Wi-Fi events say how it went. */
  const onWifi = useCallback(
    (s: Session, ssid: string) =>
      s.onEvent("wifi", (body) => {
        const e = body as WifiEvent;
        if (e.ssid !== ssid) return;
        if (e.state === "joined") finish({ ssid }, true);
        else if (e.state === "failed") finish({ ssid, error: e.error, restored: e.restored }, false);
      }),
    [finish],
  );

  /** Follows the change of `ssid` over a session, and past it if the link drops. */
  const listen = useCallback(
    (s: Session, ssid: string, since: number) => {
      onWifi(s, ssid);
      s.onDisconnect(() => {
        if (session.current !== s) return;
        session.current = null;
        if (stepRef.current !== "switching") return;
        // The screen and the phone share its one radio on a Pi 3: Bluetooth
        // may drop while Wi-Fi joins. Ask it again once, else ask the cloud.
        later(async () => {
          if (!alive.current || stepRef.current !== "switching") return;
          const id = deviceRef.current?.id;
          try {
            const again = await findOwnedScreen(id!, { scopes: ["wifi"] });
            if (!alive.current || stepRef.current !== "switching") {
              again.close();
              return;
            }
            session.current = again;
            onWifi(again, ssid);
            const now = await again.call<WifiEvent>("wifi_status");
            if (now.ssid === ssid && now.state === "joined") finish({ ssid }, true);
            else if (now.ssid === ssid && now.state === "failed")
              finish({ ssid, error: now.error, restored: now.restored }, false);
          } catch {
            // Not close any more: the cloud says how it ended.
          }
        }, RECONNECT_MS);
        follow(ssid, since);
      });
    },
    [finish, follow, onWifi],
  );

  const scan = useCallback(async () => {
    const s = session.current;
    if (!s) return;
    setScanning(true);
    setError("");
    try {
      const got = await s.call<{ networks: WifiNetwork[] }>("networks");
      setNetworks([...(got.networks ?? [])].sort((a, b) => b.signal - a.signal));
    } catch (err) {
      setError(message(err, "Couldn't read the screen's networks."));
    } finally {
      setScanning(false);
    }
  }, []);

  /** Finds the screen over Bluetooth, else falls back to the cloud. */
  const start = useCallback(async () => {
    const d = deviceRef.current;
    if (!d) return;
    end();
    setError("");
    setOutcome(null);
    setStep("finding");
    const fallback = (why: string) => {
      if (!alive.current) return;
      if (d.online && sealingKey(d)) {
        setStep("manual");
      } else {
        setError(why);
        setStep("unreachable");
      }
    };
    if (!(await ensureBluetooth())) {
      fallback("NEXIQ can't use Bluetooth. Allow it in Settings, or change Wi-Fi at the TV.");
      return;
    }
    const a = new AbortController();
    abort.current = a;
    try {
      const s = await findOwnedScreen(d.id, { scopes: ["wifi"], signal: a.signal });
      if (!alive.current || a.signal.aborted) {
        s.close();
        return;
      }
      session.current = s;
      s.onDisconnect(() => {
        if (session.current === s && stepRef.current === "networks") {
          session.current = null;
          fallback("The connection to the screen was lost. Bring your phone closer and try again.");
        }
      });
      setStep("networks");
      await scan();
    } catch (err) {
      if (a.signal.aborted) return;
      // An admin-only grant: anyone else is told why, rather than sent on.
      if (err instanceof ApiError && err.status === 403) {
        setError("Only admins can change a screen's Wi-Fi.");
        setStep("unreachable");
        return;
      }
      fallback(message(err, "The screen isn't close enough to reach over Bluetooth."));
    } finally {
      if (abort.current === a) abort.current = null;
    }
  }, [end, scan]);

  /** Moves the screen to a network. */
  const join = useCallback(
    async (ssid: string, password?: string, hidden?: boolean) => {
      const d = deviceRef.current;
      if (!d) return;
      setBusy(true);
      setError("");
      setTarget(ssid);
      const since = Date.now();
      try {
        const s = session.current;
        if (s) {
          // OS 1 screens ask an owner or admin to approve management before a
          // network change; joining is that confirmation.
          await authorizeBleManagement(s, s.info);
          listen(s, ssid, since);
          // The step first: an event can arrive before the reply's await resumes.
          setStep("switching");
          stepRef.current = "switching";
          const reply = await s.call<{ accepted?: boolean } | undefined>("wifi", {
            ssid,
            psk: password ?? "",
            ...(hidden ? { hidden } : {}),
          });
          // A screen from before P14 answers only once it has joined.
          if (!reply?.accepted) finish({ ssid }, true);
          return;
        }
        const key = sealingKey(d);
        if (!key) throw new Error("This screen needs a software update before its Wi-Fi can be changed from here.");
        const sealed = sealWifi(key, d.id, { ssid, psk: password ?? "", hidden }, randomBytes(SEAL_RANDOM));
        await changeDeviceWifi(d.id, ssid, sealed);
        setStep("switching");
        stepRef.current = "switching";
        follow(ssid, since);
      } catch (err) {
        const back = session.current ? "networks" : "manual";
        setStep(back);
        stepRef.current = back;
        setError(
          err instanceof BleError && err.code === "busy"
            ? "The screen is already changing networks. Wait a moment."
            : message(err, "The screen couldn't start changing networks."),
        );
      } finally {
        setBusy(false);
      }
    },
    [finish, follow, listen],
  );

  return {
    step,
    /** The networks the screen sees (over Bluetooth). */
    networks,
    scanning,
    scan,
    busy,
    error,
    dismissError: () => setError(""),
    outcome,
    /** The network being joined. */
    target,
    start,
    join,
    /** Stops and lets the screen go. */
    cancel: end,
    /** Whether the cloud can carry a change to this screen. */
    viaCloud: !!device && device.online && !!sealingKey(device),
  };
}

export type WifiChange = ReturnType<typeof useWifiChange>;
