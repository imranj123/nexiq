import { useCallback, useEffect, useRef, useState } from "react";
import { commandDevice, remoteCommand, type RemoteAction } from "@/lib/api";
import { findOwnedScreen } from "@/lib/ble/owner";
import { hasBluetooth } from "@/lib/ble/permissions";
import { BleError, type Session } from "@/lib/ble/session";

/**
 * How the remote reaches the screen: over Bluetooth when it's close
 * ("nearby"), through the cloud otherwise ("internet"), or the cloud while
 * Bluetooth connects ("connecting").
 */
export type LinkVia = "internet" | "connecting" | "nearby";

/** A Bluetooth session nobody presses anything on is let go. */
export const IDLE_MS = 60_000;

/** How long a press waits for the screen over Bluetooth before the cloud carries it. */
export const PRESS_MS = 3_000;

/** Codes that mean this screen won't take the remote over Bluetooth: use the cloud until it's opened again. */
const REFUSED = new Set(["unknown_op", "forbidden", "unauthorized"]);

/**
 * The remote's way to one screen (P14): presses go over Bluetooth when the
 * screen is close, and through the cloud otherwise. `open` starts looking
 * for the screen in the background as the remote opens; until it's found,
 * presses go through the cloud, so none waits on Bluetooth. Presses are
 * sent in order. A screen serves one phone at a time, so the session ends
 * when the remote closes or after a minute without presses.
 *
 * It never asks for Bluetooth permission: it uses Bluetooth only if the app
 * already may (granted while setting a screen up, or changing its Wi-Fi).
 */
export function useScreenLink(deviceId: string | undefined, online: boolean) {
  const [via, setVia] = useState<LinkVia>("internet");
  const session = useRef<Session | null>(null);
  const finding = useRef<AbortController | null>(null);
  const isOpen = useRef(false);
  /** Bluetooth refused the remote: the cloud until the remote opens again. */
  const refused = useRef(false);
  const idle = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const onlineRef = useRef(online);
  useEffect(() => {
    onlineRef.current = online;
  }, [online]);

  const drop = useCallback(() => {
    finding.current?.abort();
    finding.current = null;
    clearTimeout(idle.current);
    const s = session.current;
    session.current = null;
    s?.close();
    setVia("internet");
  }, []);

  const touch = useCallback(() => {
    clearTimeout(idle.current);
    idle.current = setTimeout(drop, IDLE_MS);
  }, [drop]);

  const connect = useCallback(async () => {
    if (!deviceId || !isOpen.current || refused.current || session.current || finding.current) return;
    if (!(await hasBluetooth().catch(() => false))) return;
    const abort = new AbortController();
    finding.current = abort;
    setVia("connecting");
    try {
      const s = await findOwnedScreen(deviceId, { scopes: ["remote"], signal: abort.signal });
      if (abort.signal.aborted || !isOpen.current) {
        s.close();
        return;
      }
      if (!s.supports("command")) {
        // A screen from before P14 has no remote over Bluetooth.
        s.close();
        refused.current = true;
        setVia("internet");
        return;
      }
      session.current = s;
      s.onDisconnect(() => {
        if (session.current !== s) return;
        session.current = null;
        setVia("internet");
      });
      setVia("nearby");
      touch();
    } catch {
      if (!abort.signal.aborted) setVia("internet");
    } finally {
      if (finding.current === abort) finding.current = null;
    }
  }, [deviceId, touch]);

  /** The remote opened: look for the screen in the background. */
  const open = useCallback(() => {
    isOpen.current = true;
    refused.current = false;
    void connect();
  }, [connect]);

  /** The remote closed: let the screen go. */
  const close = useCallback(() => {
    isOpen.current = false;
    drop();
  }, [drop]);

  useEffect(() => () => close(), [close]);

  const viaCloud = useCallback(
    async (action: RemoteAction): Promise<"sent" | "queued"> => {
      const result = await commandDevice(deviceId!, action);
      // A screen that answered at once counts as sent, like the cloud's own receipt.
      if (result === "completed") return "sent";
      return result === "queued" && onlineRef.current ? "sent" : result;
    },
    [deviceId],
  );

  const run = useCallback(
    async (action: RemoteAction): Promise<"sent" | "queued"> => {
      const s = session.current;
      if (!s?.alive) {
        // Idle let it go while the remote stayed open: find it again.
        if (isOpen.current && !session.current) void connect();
        return viaCloud(action);
      }
      touch();
      const { name, args } = remoteCommand(action);
      try {
        await s.call("command", args ? { name, args } : { name }, { timeoutMs: PRESS_MS });
        return "sent";
      } catch (err) {
        if (err instanceof BleError && REFUSED.has(err.code)) {
          refused.current = true;
          drop();
        } else if (err instanceof BleError && err.code === "timeout") {
          // A link that stopped answering: let it go, so the next press
          // doesn't wait on it too, and find the screen again.
          drop();
          if (isOpen.current) void connect();
        }
        // A failure the screen reported is final; anything else (the link
        // dropped, no answer) goes through the cloud instead.
        if (err instanceof BleError && err.code === "failed") throw err;
        return viaCloud(action);
      }
    },
    [connect, drop, touch, viaCloud],
  );

  /** One press, in order after the ones before it. Rejects as the cloud does. */
  const send = useCallback(
    (action: RemoteAction): Promise<"sent" | "queued"> => {
      const next = queue.current.then(
        () => run(action),
        () => run(action),
      );
      queue.current = next.catch(() => {});
      return next;
    },
    [run],
  );

  return { via, open, close, send };
}

export type ScreenLink = ReturnType<typeof useScreenLink>;

/** The remote's small label for how presses travel. */
export function viaLabel(via: LinkVia): string {
  return via === "nearby" ? "Nearby, over Bluetooth" : via === "connecting" ? "Looking for the screen nearby…" : "Through the internet";
}
