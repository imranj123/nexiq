// The phone's radio as a Transport (session.ts), over modules/nexiq-ble.
import { hasRadio, radio, type Found } from "../../../modules/nexiq-ble";
import { fromBase64, toBase64 } from "./protocol";
import type { Transport } from "./session";

export { hasRadio };
export type { Found };

/** Connects to a screen by the radio's id for it. One connection at a time. */
export async function connectRadio(id: string): Promise<Transport & { service: "setup" | "owner" }> {
  const { mtu, service } = await radio.connect(id);
  const subs: { remove(): void }[] = [];
  return {
    mtu,
    service,
    read: async (char) => fromBase64(await radio.read(char)),
    write: (char, value) => radio.write(char, toBase64(value)),
    onNotify(listener) {
      const s = radio.on("notify", (n) => listener(n.char, fromBase64(n.value)));
      subs.push(s);
      return () => s.remove();
    },
    onDisconnect(listener) {
      const s = radio.on("disconnected", () => listener());
      subs.push(s);
      return () => s.remove();
    },
    close() {
      subs.forEach((s) => s.remove());
      radio.disconnect();
    },
  };
}

/** Random bytes from the system's CSPRNG. */
export function randomBytes(n: number): Uint8Array {
  return fromBase64(radio.randomBytes(n));
}

let scanUsers = 0;
/** Shared scan leases keep a departing landing page from stopping setup's scan. */
export function scanForScreens(listener: (f: Found) => void, onError?: () => void, service: "setup" | "owner" = "setup"): () => void {
  const sub = radio.on("found", f => { if (f.service === service) listener(f); });
  let stopped = false;
  let errors: { remove(): void } | undefined;
  const stop = () => {
    if (stopped) return;
    stopped = true;
    sub.remove(); errors?.remove();
    if (--scanUsers === 0) radio.stopScan();
  };
  scanUsers++;
  try {
    if (onError) errors = radio.on("scanError", () => { stop(); onError(); });
    if (scanUsers === 1) radio.startScan();
  } catch (error) { stop(); throw error; }
  return stop;
}

/** Claimed screens' owner beacons, as the radio hears them. Returns a stop. */
export function scanForOwned(listener: (f: Found) => void): () => void {
  const sub = radio.on("found", (f) => {
    if (f.service === "owner") listener(f);
  });
  radio.startScan();
  return () => {
    sub.remove();
    radio.stopScan();
  };
}

/** The system's own card (iOS 18+, Android's device dialog): a screen's id, or null. */
export function pickScreen(): Promise<string | null> {
  return radio.showPicker();
}

/** Whether Bluetooth is on and the app may use it. */
export function radioState(): string {
  return radio.state();
}
