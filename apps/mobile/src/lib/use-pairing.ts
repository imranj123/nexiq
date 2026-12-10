import { haptic, performWithFeedback } from "@/lib/haptics";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  claimDevice,
  createClaimIntent,
  getClaimIntent,
  getSetupInfo,
  listSetupNetworks,
  LocalError,
  LOCAL_API,
  openSetupSession,
  provisionScreen,
  type SetupInfo,
  type WifiNetwork,
} from "@/lib/api";
import { canJoin, joinSetupNetwork, leaveSetupNetwork } from "../../modules/nexiq-wifi";

/**
 * connect: join the screen's setup network and open a session with its PIN.
 * wifi: pick the venue's network. joining: the screen is joining it and the
 * cloud is claiming it. pair: the code the screen shows (a screen already
 * online, or a claim that didn't go through). done: it's in the fleet.
 */
export type PairingStep = "connect" | "wifi" | "joining" | "pair" | "done";

/** What the TV shows, and its setup QR code carries (nexiq://setup?…). */
export interface SetupLink {
  ssid: string;
  psk: string;
  pin: string;
  device?: string;
}

/** Reads a setup link's query (from the deep link's params). */
export function parseSetupLink(params: Record<string, string | string[] | undefined>): SetupLink | null {
  const one = (k: string) => {
    const v = params[k];
    return (Array.isArray(v) ? v[0] : v)?.trim() ?? "";
  };
  const link = { ssid: one("ssid"), psk: one("psk"), pin: one("pin"), device: one("device") || undefined };
  return link.ssid && link.psk && link.pin ? link : null;
}

/** How often, and how long, to follow the claim once the screen left its network. */
const FOLLOW_MS = 3000;
const FOLLOW_LIMIT = 60;
/** The screen answers, then drops its network about a second later. */
const HAND_OFF_MS = 2500;

const NOT_THERE =
  "Can't reach the screen. Join its network (NEXIQ-XXXX, password on the TV) in Settings, then try again.";

/** What to tell someone when the screen's claim didn't go through (also used by use-ble-setup). */
export function rejection(reason?: string): string {
  switch (reason) {
    case "wrong_org":
      return "This screen belongs to another organization.";
    case "plan_limit":
      return "Your plan has no room for another screen. Change it in Billing, then add this screen again.";
    case "used":
      return "This setup was already used. Enter the code the screen shows instead.";
    case "expired":
      return "The setup expired before the screen came online. Enter the code it shows.";
    default:
      return "The screen couldn't be added automatically. Enter the code it shows.";
  }
}

function message(err: unknown, fallback: string): string {
  if (err instanceof LocalError && err.code === "wrong_pin") return "That PIN doesn't match the one on the screen.";
  if (err instanceof LocalError && err.code === "locked") {
    return `Too many wrong PINs. Try again in ${err.retryAfter ?? "a few"} seconds.`;
  }
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * Adding a screen, as one flow:
 *
 * 1. While the phone is still online, mint a claim intent.
 * 2. Join the screen's setup network (by the app itself where it can, else in
 *    Settings) and open a session with the PIN the TV shows.
 * 3. Pick the venue's Wi-Fi; the screen joins it and presents the intent to
 *    the cloud, which adds it to this organization.
 * 4. Back on the phone's own network, follow the intent until it's claimed.
 *
 * A screen already online (Ethernet) or a claim that didn't go through falls
 * back to the pairing code on the TV.
 */
export function usePairing(initial?: SetupLink | null) {
  const [step, setStep] = useState<PairingStep>("connect");
  const [link, setLinkState] = useState<SetupLink>(initial ?? { ssid: "", psk: "", pin: "" });
  const [status, setStatus] = useState<SetupInfo | null>(null);
  const [networks, setNetworks] = useState<WifiNetwork[]>([]);
  const [scanning, setScanning] = useState(false);
  /** The screen's setup API couldn't be reached: the phone isn't on its network. */
  const [unreachable, setUnreachable] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [paired, setPaired] = useState<{ id: string; name: string } | null>(null);
  const session = useRef("");
  const intent = useRef<{ id: string; token: string } | null>(null);
  const following = useRef<ReturnType<typeof setInterval> | null>(null);
  const joined = useRef(false);

  const stopFollowing = () => {
    if (following.current) clearInterval(following.current);
    following.current = null;
  };

  const leave = useCallback(async () => {
    if (!joined.current) return;
    joined.current = false;
    await leaveSetupNetwork().catch(() => {});
  }, []);

  useEffect(
    () => () => {
      stopFollowing();
      void leave();
    },
    [leave],
  );

  const setLink = useCallback((patch: Partial<SetupLink>) => {
    setLinkState((current) => ({ ...current, ...patch }));
  }, []);

  /** Reads the screen's networks over the open session. */
  const scan = useCallback(async () => {
    if (!session.current) return;
    setScanning(true);
    setError("");
    try {
      const nets = await listSetupNetworks(session.current);
      setNetworks([...nets].sort((a, b) => b.signal - a.signal));
      setUnreachable(false);
    } catch (err) {
      setError(message(err, "Couldn't read the screen's networks."));
    } finally {
      setScanning(false);
    }
  }, []);

  const connect = useCallback(async () => {
    const { ssid, psk, pin } = link;
    if (!pin) {
      setError("Enter the PIN shown on the screen.");
      return;
    }
    setBusy(true);
    setScanning(true);
    setError("");
    try {
      // 1. The intent, while there is internet. Without one (no rights, no
      //    connection) the screen is paired by its code at the end instead.
      if (!intent.current) {
        try {
          const made = await createClaimIntent();
          intent.current = { id: made.id, token: made.intent };
        } catch {
          intent.current = null;
        }
      }
      // 2. The setup network.
      if (canJoin && ssid && psk) {
        await joinSetupNetwork(ssid, psk);
        joined.current = true;
      }
      let info: SetupInfo;
      try {
        info = await getSetupInfo();
      } catch {
        setUnreachable(true);
        setError(NOT_THERE);
        return;
      }
      setStatus(info);
      setUnreachable(false);
      const opened = await openSetupSession(pin);
      session.current = opened.token;
      if (info.claimed) {
        // Already someone's: nothing to provision here.
        setError("This screen is already in a fleet. Remove it there first to add it here.");
        return;
      }
      setStep("wifi");
      await scan();
    } catch (err) {
      setError(message(err, "Couldn't connect to the screen."));
    } finally {
      setBusy(false);
      setScanning(false);
    }
  }, [link, scan]);

  // A setup link (from the TV's QR code) connects straight away.
  const started = useRef(false);
  useEffect(() => {
    if (started.current || !initial) return;
    started.current = true;
    void connect();
  }, [initial, connect]);

  /** Follows the claim intent until the cloud has the screen. */
  const follow = useCallback(() => {
    const current = intent.current;
    stopFollowing();
    if (!current) {
      setStep("pair");
      return;
    }
    let checks = 0;
    following.current = setInterval(async () => {
      checks += 1;
      try {
        const got = await getClaimIntent(current.id);
        if (got.status === "claimed" && got.device) {
          stopFollowing();
          setPaired({ id: got.device.id, name: got.device.name || got.device.id });
          haptic("success");
          setStep("done");
          return;
        }
        if (got.status === "rejected" || got.status === "expired") {
          stopFollowing();
          setError(rejection(got.status === "expired" ? "expired" : got.reason));
          setStep("pair");
          return;
        }
      } catch {
        // Still between networks: keep trying.
      }
      if (checks >= FOLLOW_LIMIT) {
        stopFollowing();
        setError(
          "The screen didn't come online. If it shows its setup screen again, check the Wi-Fi password and start over.",
        );
        setStep("connect");
      }
    }, FOLLOW_MS);
  }, []);

  const join = useCallback(
    async (ssid: string, password?: string) => {
      setBusy(true);
      setError("");
      try {
        await provisionScreen(session.current, {
          wifi: { ssid, psk: password || undefined },
          claim_intent: intent.current?.token,
          timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        });
        // The session ends with the setup network.
        session.current = "";
        setStep("joining");
        // The screen drops its network to join the venue's; the phone goes
        // back to its own, where the cloud tells us how the claim went.
        setTimeout(() => {
          void leave().then(follow);
        }, HAND_OFF_MS);
      } catch (err) {
        setError(message(err, "The screen couldn't start joining that network."));
      } finally {
        setBusy(false);
      }
    },
    [follow, leave],
  );

  const pair = useCallback(async (code: string, name?: string) => {
    setBusy(true);
    setError("");
    try {
      const { device } = await performWithFeedback(() => claimDevice(code.trim(), name?.trim() || undefined));
      setPaired({ id: device.id, name: device.name || device.id });
      setStep("done");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Pairing failed");
    } finally {
      setBusy(false);
    }
  }, []);

  return {
    step,
    /** Whether the app joins the setup network itself (else in Settings). */
    canJoin,
    link,
    setLink,
    connect,
    /** Skip setup, for a screen that's already online. */
    skipToPair: () => {
      stopFollowing();
      void leave();
      setStep("pair");
    },
    /** Back to the start (or the network list, while the session lasts). */
    backToWifi: () => {
      stopFollowing();
      setError("");
      setStep(session.current ? "wifi" : "connect");
    },
    status,
    networks,
    scanning,
    unreachable,
    playerAddress: LOCAL_API,
    scan,
    join,
    pair,
    busy,
    error,
    dismissError: () => setError(""),
    paired,
  };
}

export type Pairing = ReturnType<typeof usePairing>;
