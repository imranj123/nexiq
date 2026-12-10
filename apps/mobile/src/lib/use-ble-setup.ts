import { haptic, performWithFeedback } from "@/lib/haptics";
import { useCallback, useEffect, useRef, useState } from "react";
import * as Device from "expo-device";
import {
  ApiError,
  claimDevice,
  createClaimIntent,
  createSetupGrant,
  getClaimIntent,
  type WifiNetwork,
} from "@/lib/api";
import { ensureBluetooth } from "@/lib/ble/permissions";
import { HANDSHAKE_RANDOM } from "@/lib/ble/protocol";
import {
  connectRadio,
  hasRadio,
  pickScreen,
  radioState,
  randomBytes,
  scanForScreens,
} from "@/lib/ble/radio";
import {
  BleError,
  readInfo,
  Session,
  type ScreenInfo,
  type StatusEvent,
} from "@/lib/ble/session";
import { rejection } from "@/lib/use-pairing";

/**
 * find: looking for screens close by. connecting: the handshake. confirm:
 * compare the code on the TV. wifi: pick the venue's network. joining: the
 * screen is joining it and the cloud is claiming it. pair: the code the
 * screen shows, when the claim didn't go through. done: it's in the fleet.
 */
export type BleStep =
  | "find"
  | "connecting"
  | "confirm"
  | "wifi"
  | "joining"
  | "pair"
  | "done"
  | "recovery-ready";

/** A screen waiting to be set up, as the radio hears it. */
export interface NearbyScreen {
  id: string;
  name: string;
  rssi: number;
  seen: number;
}

/** How often, and how long, to follow the claim on the cloud. */
const FOLLOW_MS = 3000;
const FOLLOW_LIMIT = 60;
/** A screen not heard for this long has gone. */
const FORGET_MS = 10_000;

function message(err: unknown, fallback: string): string {
  if (err instanceof BleError || err instanceof ApiError)
    return err.message || fallback;
  return err instanceof Error && err.message && !err.message.startsWith("ble:")
    ? err.message
    : fallback;
}

/** What the screen says when it couldn't join. */
function joinFailure(e: StatusEvent): string {
  switch (e.error) {
    case "wifi_join_failed":
      return "The screen couldn't join that network. Check the password and try again.";
    case "cloud_unreachable":
      return "The screen joined the network but can't reach the internet. Check the network, or pick another.";
    default:
      return "The screen couldn't finish joining. Try again, or pick another network.";
  }
}

/**
 * Setting a screen up over Bluetooth (ADR 0018), the sibling of usePairing:
 *
 * 1. While online (the phone never leaves its network), mint a claim intent
 *    and, for a screen the organization is expecting, a setup grant.
 * 2. Connect and run the handshake. With a grant the screen trusts the phone
 *    at once; otherwise the person checks the TV shows the same 4 digits.
 * 3. Pick the venue's Wi-Fi. The screen joins it and presents the intent to
 *    the cloud. A wrong password comes back over Bluetooth, to fix in place.
 * 4. Follow the intent on the cloud until the screen is claimed.
 *
 * `initial` is a screen's radio id, from the "screen nearby" notification.
 * Without one, it starts looking at once unless `scan` is false.
 */
export function useBleSetup(
  initial?: string | null,
  { scan: autoScan = true }: { scan?: boolean } = {},
) {
  const [step, setStep] = useState<BleStep>("find");
  const [nearby, setNearby] = useState<NearbyScreen[]>([]);
  const [screen, setScreen] = useState<ScreenInfo | null>(null);
  const [code, setCode] = useState("");
  const [networks, setNetworks] = useState<WifiNetwork[]>([]);
  const [scanning, setScanning] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [paired, setPaired] = useState<{ id: string; name: string } | null>(
    null,
  );
  /** Bluetooth is off, or the app may not use it. */
  const [blocked, setBlocked] = useState(false);
  const session = useRef<Session | null>(null);
  const intent = useRef<{ id: string; token: string } | null>(null);
  const following = useRef<ReturnType<typeof setInterval> | null>(null);
  const stopScan = useRef<(() => void) | null>(null);
  // Read by the disconnect handler, which outlives the render it was made in.
  const stepRef = useRef<BleStep>("find");
  useEffect(() => {
    stepRef.current = step;
  }, [step]);

  const stopFollowing = () => {
    if (following.current) clearInterval(following.current);
    following.current = null;
  };

  const end = useCallback(() => {
    const s = session.current;
    session.current = null;
    s?.close();
  }, []);

  const find = useCallback(async () => {
    stopScan.current?.();
    stopScan.current = null;
    if (!hasRadio) return;
    if (!(await ensureBluetooth())) {
      setBlocked(true);
      return;
    }
    const state = radioState();
    if (state === "poweredOff" || state === "unauthorized") {
      setBlocked(true);
      return;
    }
    setBlocked(false);
    try {
      // A new screen advertises its setup UUID alone (a legacy
      // advertisement holds no more): its name and signal are all there is
      // until Info is read.
      stopScan.current = scanForScreens((f) => {
        const now = Date.now();
        setNearby((list) => {
          const rest = list.filter(
            (s) => s.id !== f.id && now - s.seen < FORGET_MS,
          );
          const name = f.name || "NEXIQ screen";
          return [...rest, { id: f.id, name, rssi: f.rssi, seen: now }].sort(
            (a, b) => b.rssi - a.rssi,
          );
        });
      }, () => {
        setScanning(false);
        setError("Bluetooth scanning stopped. Tap Find again, or turn Bluetooth off and back on.");
      });
    } catch (err) {
      setBlocked(true);
      setError(message(err, "Turn Bluetooth on to find screens nearby."));
    }
  }, []);

  const scanOnMount = useRef(autoScan && !initial);
  useEffect(() => {
    if (scanOnMount.current) void find();
    return () => {
      stopScan.current?.();
      stopFollowing();
      end();
    };
  }, [find, end]);

  /** Back to looking, with what went wrong. */
  const restart = useCallback(
    (why: string) => {
      end();
      stopFollowing();
      setScreen(null);
      setCode("");
      setError(why);
      setStep("find");
      void find();
    },
    [end, find],
  );

  const scan = useCallback(async () => {
    const s = session.current;
    if (!s) return;
    setScanning(true);
    setError("");
    try {
      const got = await s.call<{ networks: WifiNetwork[] }>("networks");
      setNetworks(
        [...(got.networks ?? [])].sort((a, b) => b.signal - a.signal),
      );
    } catch (err) {
      setError(message(err, "Couldn't read the screen's networks."));
    } finally {
      setScanning(false);
    }
  }, []);

  const authorized = useCallback(async () => {
    setCode("");
    setStep("wifi");
    await scan();
  }, [scan]);

  /** Connects to a screen by the radio's id for it. */
  const connect = useCallback(
    async (id: string) => {
      stopScan.current?.();
      stopScan.current = null;
      end();
      setError("");
      setStep("connecting");
      setBusy(true);
      if (!(await ensureBluetooth())) {
        setBusy(false);
        setBlocked(true);
        setStep("find");
        return;
      }
      // The intent, while there's internet. Without one (no rights, no
      // connection) the screen is paired by its code at the end instead.
      const minted = intent.current
        ? Promise.resolve()
        : createClaimIntent()
            .then((m) => {
              intent.current = { id: m.id, token: m.intent };
            })
            .catch(() => {
              intent.current = null;
            });
      try {
        const t = await connectRadio(id);
        if (t.service !== "setup") {
          t.close();
          restart("That screen is already set up.");
          return;
        }
        const info = await readInfo(t);
        setScreen(info);
        if (info.claimed) {
          t.close();
          restart(
            "This screen is already in a fleet. Remove it there first to add it here.",
          );
          return;
        }
        // Asked for alongside the handshake; a screen the organization isn't
        // expecting answers 404, and the person compares codes instead.
        const grant = info.recovery
          ? Promise.resolve(null)
          : createSetupGrant(info.device_id, info.setup_nonce).catch(
              () => null,
            );
        const s = await Session.start(
          t,
          randomBytes(HANDSHAKE_RANDOM),
          Device.deviceName ?? undefined,
          info,
        );
        session.current = s;
        s.onDisconnect(() => {
          if (session.current !== s) return;
          session.current = null;
          // Once it's joining, the screen may leave Bluetooth; the cloud has the rest.
          if (
            stepRef.current !== "joining" &&
            stepRef.current !== "done" &&
            stepRef.current !== "pair" &&
            stepRef.current !== "recovery-ready"
          ) {
            restart(
              "The connection to the screen was lost. Bring your phone closer and try again.",
            );
          }
        });
        await minted;
        const g = await grant;
        if (g) {
          try {
            await s.call("grant", { grant: g.grant });
            await authorized();
            return;
          } catch {
            // Fall back to the code.
          }
        }
        setCode(s.code);
        setStep("confirm");
      } catch (err) {
        restart(
          message(
            err,
            "Couldn't connect to the screen. Bring your phone closer and try again.",
          ),
        );
      } finally {
        setBusy(false);
      }
    },
    [authorized, end, restart],
  );

  // From the "screen nearby" notification: straight to that screen.
  const started = useRef(false);
  useEffect(() => {
    if (started.current || !initial) return;
    started.current = true;
    void connect(initial);
  }, [initial, connect]);

  /** The system's card (iOS 18+, Android's device dialog), then connect. */
  const pick = useCallback(async () => {
    try {
      const id = await pickScreen();
      if (id) await connect(id);
    } catch (err) {
      setError(message(err, "Couldn't open the screen picker."));
    }
  }, [connect]);

  /** The codes match. */
  const confirm = useCallback(async () => {
    const s = session.current;
    if (!s) return;
    setBusy(true);
    setError("");
    try {
      await s.call("confirm");
      await authorized();
    } catch (err) {
      restart(message(err, "The screen didn't accept that. Try again."));
    } finally {
      setBusy(false);
    }
  }, [authorized, restart]);

  /** The codes differ: someone else's phone, or someone else's screen. */
  const reject = useCallback(async () => {
    await session.current?.call("reject").catch(() => {});
    restart(
      "The codes didn't match, so nothing was sent. Make sure you're next to the right screen.",
    );
  }, [restart]);

  /** Follows the claim intent until the cloud has the screen. */
  const follow = useCallback(() => {
    const current = intent.current;
    stopFollowing();
    if (!current) return;
    let checks = 0;
    following.current = setInterval(async () => {
      checks += 1;
      try {
        const got = await getClaimIntent(current.id);
        if (got.status === "claimed" && got.device) {
          stopFollowing();
          end();
          setPaired({
            id: got.device.id,
            name: got.device.name || got.device.id,
          });
          haptic("success");
          setStep("done");
          return;
        }
        if (got.status === "rejected" || got.status === "expired") {
          stopFollowing();
          end();
          setError(
            rejection(got.status === "expired" ? "expired" : got.reason),
          );
          setStep("pair");
          return;
        }
      } catch {
        // A blip: keep trying.
      }
      if (checks >= FOLLOW_LIMIT) {
        stopFollowing();
        end();
        setError(
          "The screen didn't come online. Check it shows its setup screen, then try again.",
        );
        setStep("pair");
      }
    }, FOLLOW_MS);
  }, [end]);

  const join = useCallback(
    async (ssid: string, password?: string) => {
      const s = session.current;
      if (!s) return;
      setBusy(true);
      setError("");
      const recovery = screen?.recovery === true;
      const off = s.onStatus((e) => {
        if (recovery && e.state === "online") {
          off();
          stopFollowing();
          end();
          setStep("recovery-ready");
          return;
        }
        if (e.state === "failed") {
          off();
          stopFollowing();
          setError(joinFailure(e));
          setStep("wifi");
        } else if (e.claim_rejected) {
          off();
          stopFollowing();
          end();
          setError(rejection(e.claim_rejected));
          setStep("pair");
        } else if (e.state === "online" && !intent.current) {
          // Online without an intent: the code on the screen finishes it.
          off();
          end();
          setStep("pair");
        }
      });
      try {
        await s.call("provision", {
          wifi: { ssid, psk: password || undefined },
          ...(recovery
            ? {}
            : {
                claim_intent: intent.current?.token,
                timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
              }),
        });
        setStep("joining");
        if (recovery) {
          let checks = 0;
          following.current = setInterval(() => {
            void s
              .call<StatusEvent>("status")
              .then((e) => {
                if (e.state === "online") {
                  off();
                  stopFollowing();
                  end();
                  setStep("recovery-ready");
                } else if (e.state === "failed") {
                  off();
                  stopFollowing();
                  setError(joinFailure(e));
                  setStep("wifi");
                }
              })
              .catch(() => {
                off();
                stopFollowing();
                restart(
                  "The recovery connection was lost. Reconnect to check Wi-Fi.",
                );
              });
            if (++checks >= FOLLOW_LIMIT) {
              off();
              stopFollowing();
              setError("Wi-Fi is taking too long. Try another network.");
              setStep("wifi");
            }
          }, FOLLOW_MS);
        } else {
          follow();
        }
      } catch (err) {
        off();
        setError(
          message(err, "The screen couldn't start joining that network."),
        );
      } finally {
        setBusy(false);
      }
    },
    [end, follow, restart, screen?.recovery],
  );

  const pair = useCallback(async (pairing: string, name?: string) => {
    setBusy(true);
    setError("");
    try {
      const { device } = await performWithFeedback(() => claimDevice(pairing.trim(), name?.trim() || undefined));
      setPaired({ id: device.id, name: device.name || device.id });
      setStep("done");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Pairing failed");
    } finally {
      setBusy(false);
    }
  }, []);

  return {
    /** Whether this build has the radio; without it, setup is over Wi-Fi. */
    available: hasRadio,
    step,
    nearby,
    blocked,
    find,
    pick,
    connect,
    screen,
    /** The four digits to compare with the TV (confirm step). */
    code,
    confirm,
    reject,
    networks,
    scanning,
    scan,
    join,
    pair,
    /** Back to the network list while connected, else to looking. */
    backToWifi: () => {
      stopFollowing();
      setError("");
      if (session.current) setStep("wifi");
      else restart("");
    },
    /** Stops everything, for "Set up another way". */
    cancel: () => {
      stopScan.current?.();
      stopScan.current = null;
      stopFollowing();
      end();
    },
    busy,
    error,
    dismissError: () => setError(""),
    paired,
  };
}

export type BleSetup = ReturnType<typeof useBleSetup>;
