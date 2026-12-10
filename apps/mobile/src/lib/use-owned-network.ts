import { useEffect, useRef, useState } from "react";
import { getDevice } from "@/lib/api";
import { authorizeBleManagement } from "@/lib/ble/management";
import { connectOwner } from "@/lib/ble/owner";

export function useOwnedNetwork(id: string, allowed: boolean) {
  const generation = useRef(0);
  const [name, setName] = useState("Screen");
  const [link, setLink] = useState<Awaited<
    ReturnType<typeof connectOwner>
  > | null>(null);
  const [ssid, setSSID] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    ++generation.current;
    if (!id || !allowed) {
      setLink(null);
      return;
    }
    const abort = new AbortController();
    let connection: Awaited<ReturnType<typeof connectOwner>> | undefined;
    setBusy(true);
    setLink(null);
    setDone(false);
    setError("");
    setSSID("");
    setPassword("");
    void (async () => {
      try {
        const device = await getDevice(id);
        if (abort.signal.aborted) return;
        setName(device.name);
        connection = await connectOwner(id, abort.signal);
        if (!abort.signal.aborted) setLink(connection);
      } catch (err) {
        if (!abort.signal.aborted)
          setError(
            err instanceof Error
              ? err.message
              : "Couldn't connect to the screen.",
          );
      } finally {
        if (!abort.signal.aborted) setBusy(false);
      }
    })();
    return () => {
      ++generation.current;
      abort.abort();
      connection?.session.close();
    };
  }, [id, allowed, attempt]);
  async function save() {
    if (!link || busy || !ssid.trim() || !allowed) return;
    const current = generation.current;
    setBusy(true);
    setError("");
    try {
      await authorizeBleManagement(link.session, link.info);
      if (current !== generation.current) return;
      await link.session.call("wifi", { ssid: ssid.trim(), psk: password });
      if (current !== generation.current) return;
      setPassword("");
      setDone(true);
    } catch (err) {
      if (current !== generation.current) return;
      setError(
        err instanceof Error
          ? err.message
          : "Couldn't change Wi-Fi. Check the screen and try again.",
      );
    } finally {
      if (current === generation.current) setBusy(false);
    }
  }
  return {
    name,
    connected: !!link,
    ssid,
    setSSID,
    setPassword,
    busy,
    done,
    error,
    clearError: () => setError(""),
    retry: () => setAttempt((n) => n + 1),
    save,
  };
}
