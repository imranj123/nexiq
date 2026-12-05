import { EventEmitter, requireOptionalNativeModule, type EventSubscription } from "expo-modules-core";

/** A screen the radio heard. */
export interface Found {
  /** The platform's handle for it (an iOS peripheral UUID; an Android address). */
  id: string;
  name?: string | null;
  rssi: number;
  service: "setup" | "owner";
  /**
   * The advertisement's service data, base64 (protocol/ble-setup.md,
   * "Advertising"): the owner token. Empty for a new screen, which
   * advertises its setup UUID alone.
   */
  data: string;
}

type Events = {
  found: (f: Found) => void;
  scanError: (error: { code: number }) => void;
  notify: (n: { char: "handshake" | "reply"; value: string }) => void;
  disconnected: (d: { id: string }) => void;
};

type Native = {
  bluetoothAuthorized?(): boolean;
  state(): "poweredOn" | "poweredOff" | "unauthorized" | "unsupported" | "unknown";
  startScan(): void;
  stopScan(): void;
  connect(id: string): Promise<{ mtu: number; service: "setup" | "owner" }>;
  read(char: "info"): Promise<string>;
  write(char: "handshake" | "request", value: string): Promise<void>;
  disconnect(): void;
  randomBytes(count: number): string;
  showPicker(): Promise<string | null>;
  nearbyNotifications(): boolean;
  setNearbyNotifications(enabled: boolean): Promise<boolean | void> | void;
};

const native = requireOptionalNativeModule<Native & InstanceType<typeof EventEmitter<Events>>>("NexiqBle");

/**
 * Whether this build has the radio. Without it (web, Expo Go, a build
 * before this module) screens are set up over their setup network.
 */
export const hasRadio = native != null;

function need(): Native & InstanceType<typeof EventEmitter<Events>> {
  if (!native) throw new Error("This build can't use Bluetooth.");
  return native;
}

/**
 * The radio: it only moves bytes (the protocol is src/lib/ble). One
 * connection at a time.
 */
export const radio = {
  /** Query authorization without creating a central manager or prompting. */
  bluetoothAuthorized: () => native?.bluetoothAuthorized?.() ?? false,
  state: () => (native ? native.state() : "unsupported"),
  startScan: () => need().startScan(),
  stopScan: () => native?.stopScan(),
  connect: (id: string) => need().connect(id),
  read: (char: "info") => need().read(char),
  write: (char: "handshake" | "request", value: string) => need().write(char, value),
  disconnect: () => native?.disconnect(),
  /** Bytes from the system's CSPRNG, base64. */
  randomBytes: (count: number) => need().randomBytes(count),
  /** The system's accessory card: resolves with a screen's id, or null. */
  showPicker: () => (native ? native.showPicker() : Promise.resolve(null)),
  /** Whether "A NEXIQ screen is nearby" notifications are on. */
  nearbyNotifications: () => native?.nearbyNotifications() ?? false,
  /**
   * Turns them on or off; they keep going while the app is closed. Resolves
   * false when iOS refused notifications.
   */
  setNearbyNotifications: async (enabled: boolean): Promise<boolean> => {
    if (!native) return false;
    const got = await native.setNearbyNotifications(enabled);
    return enabled && got !== false;
  },
  on<E extends keyof Events>(event: E, listener: Events[E]): EventSubscription {
    return need().addListener(event, listener);
  },
};
