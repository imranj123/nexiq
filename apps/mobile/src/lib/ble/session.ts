// One connection to a screen over BLE (protocol/ble-setup.md): the Info
// read, the handshake, then requests and events over sealed records. It runs
// over a Transport, which the radio (modules/nexiq-ble) provides on a phone
// and a fake screen provides in jest.
import {
  Assembler,
  DEVICE_TO_PHONE,
  deviceId,
  fragment,
  fromBase64,
  Handshake,
  HANDSHAKE_RANDOM,
  Opener,
  PHONE_TO_DEVICE,
  Sealer,
} from "./protocol";

/** One GATT connection: bytes in, bytes out. */
export interface Transport {
  /** The negotiated ATT MTU. */
  readonly mtu: number;
  read(char: "info"): Promise<Uint8Array>;
  write(char: "handshake" | "request", value: Uint8Array): Promise<void>;
  /** Notifications on Handshake and Reply; returns an unsubscribe. */
  onNotify(
    listener: (char: "handshake" | "reply", value: Uint8Array) => void,
  ): () => void;
  onDisconnect(listener: () => void): () => void;
  close(): void;
}

/** The screen's Info characteristic. */
export interface ScreenInfo {
  v: number;
  device_id: string;
  public_key: string;
  name: string;
  model?: string;
  version: string;
  claimed: boolean;
  /** Firmware repair; Wi-Fi only, followed by normal pairing after reboot. */
  recovery?: boolean;
  setup_nonce: string;
  management?: { required: boolean; nonce?: string };
  services: string[];
  /**
   * The operations the service answers once authorized (P14). Absent on an
   * older screen: then the owner service's `wifi` replies only once joined.
   */
  ops?: string[];
}

/** An operation the screen refused, with its stable code. */
export class BleError extends Error {
  constructor(
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "BleError";
  }
}

/** A status event: provisioning moved (the setup API's ProvisionStatus). */
export interface StatusEvent {
  state: string;
  error?: string;
  claim_rejected?: string;
}

const HANDSHAKE_TIMEOUT_MS = 15_000;
/** A Wi-Fi event: the screen moving to a new network (owner service, P14). */
export interface WifiEvent {
  state: "idle" | "joining" | "checking" | "joined" | "failed";
  ssid?: string;
  /** join_failed, no_internet or timeout. */
  error?: string;
  /** The network it went back to; "" when it fell back to its setup network. */
  restored?: string;
}

/** The screen gives an operation 30 s (joining Wi-Fi can take most of it). */
const CALL_TIMEOUT_MS = 35_000;
const utf8 = new TextEncoder();
const text = new TextDecoder();

function lost(): BleError {
  return new BleError(
    "disconnected",
    "The connection to the screen was lost. Bring your phone closer and try again.",
  );
}

/** Reads Info and checks that the screen's id is its key's. */
export async function readInfo(t: Transport): Promise<ScreenInfo> {
  let info: ScreenInfo;
  try {
    info = JSON.parse(text.decode(await t.read("info"))) as ScreenInfo;
  } catch {
    throw new BleError("bad_info", "That doesn't look like a NEXIQ screen.");
  }
  if (info.v !== 1)
    throw new BleError(
      "version",
      "This screen needs a newer version of the app.",
    );
  if (
    !info.public_key ||
    deviceId(fromBase64(info.public_key)) !== info.device_id
  ) {
    throw new BleError("bad_info", "The screen's identity doesn't check out.");
  }
  return info;
}

/** An open, encrypted session with one screen. */
export class Session {
  /** The four digits the TV shows, for the person to compare. */
  readonly code: string;
  private readonly seal: Sealer;
  private readonly open: Opener;
  private readonly replies = new Assembler();
  private readonly pending = new Map<number, { resolve: (b: unknown) => void; reject: (e: Error) => void; timer: ReturnType<typeof setTimeout> }>();
  private readonly listeners = new Set<{ event: string; fn: (body: unknown) => void }>();
  private readonly dropped = new Set<() => void>();
  private nextId = 1;
  private closed = false;
  private readonly unsubscribe: (() => void)[];

  private constructor(
    private readonly t: Transport,
    readonly info: ScreenInfo,
    keys: {
      phoneToDevice: Uint8Array;
      deviceToPhone: Uint8Array;
      code: string;
    },
  ) {
    this.code = keys.code;
    this.seal = new Sealer(keys.phoneToDevice, PHONE_TO_DEVICE);
    this.open = new Opener(keys.deviceToPhone, DEVICE_TO_PHONE);
    this.unsubscribe = [
      t.onNotify((char, value) => {
        if (char === "reply") this.onReply(value);
      }),
      t.onDisconnect(() => this.fail(lost())),
    ];
  }

  /**
   * Reads Info (unless given), then the handshake. `random` gives
   * HANDSHAKE_RANDOM bytes from a CSPRNG; `phone` is the name the TV shows.
   */
  static async start(
    t: Transport,
    random: Uint8Array,
    phone?: string,
    known?: ScreenInfo,
  ): Promise<Session> {
    const info = known ?? (await readInfo(t));
    if (random.length < HANDSHAKE_RANDOM)
      throw new Error("ble: not enough randomness");
    const hs = new Handshake(fromBase64(info.public_key), random);
    const incoming = new Assembler();
    const queue: object[] = [];
    let waiting: ((m: object) => void) | null = null;
    let broken: Error | null = null;
    let fail: ((e: Error) => void) | null = null;
    const offNotify = t.onNotify((char, value) => {
      if (char !== "handshake") return;
      try {
        const msg = incoming.add(value);
        if (!msg) return;
        const m = JSON.parse(text.decode(msg)) as object;
        if (waiting) {
          const w = waiting;
          waiting = null;
          w(m);
        } else queue.push(m);
      } catch (err) {
        broken = err as Error;
        fail?.(broken);
      }
    });
    const offDrop = t.onDisconnect(() => {
      broken = lost();
      fail?.(broken);
    });
    const next = <T>(t_: string) =>
      new Promise<T>((resolve, reject) => {
        const timer = setTimeout(
          () =>
            reject(new BleError("timeout", "The screen stopped answering.")),
          HANDSHAKE_TIMEOUT_MS,
        );
        const done = (m: object) => {
          clearTimeout(timer);
          const msg = m as {
            t?: string;
            error?: { code?: string; detail?: string };
          };
          if (msg.t !== t_) {
            reject(
              msg.error?.code === "locked"
                ? new BleError(
                    "locked",
                    msg.error.detail ||
                      "Too many attempts. Try again in a few minutes.",
                  )
                : new BleError(
                    "handshake",
                    msg.error?.detail ||
                      "The screen didn't follow the handshake.",
                  ),
            );
            return;
          }
          resolve(m as T);
        };
        fail = (e) => {
          clearTimeout(timer);
          reject(e);
        };
        if (broken) fail(broken);
        else if (queue.length) done(queue.shift()!);
        else waiting = done;
      });
    const send = async (m: object) => {
      for (const f of fragment(utf8.encode(JSON.stringify(m)), t.mtu))
        await t.write("handshake", f);
    };
    try {
      await send(hs.hello(phone));
      await send(
        hs.onCommit(
          await next<{ t: "commit"; pk: string; c: string; sig: string }>(
            "commit",
          ),
        ),
      );
      const keys = hs.onReveal(
        await next<{ t: "reveal"; n: string }>("reveal"),
      );
      return new Session(t, info, keys);
    } catch (err) {
      if (err instanceof BleError) throw err;
      throw new BleError(
        "handshake",
        "The screen's identity doesn't check out.",
      );
    } finally {
      offNotify();
      offDrop();
    }
  }

  /**
   * Sends one operation; resolves with its body, or rejects with a BleError.
   * `timeoutMs` shortens the wait for operations a person is waiting on.
   */
  async call<T = unknown>(op: string, body?: unknown, { timeoutMs = CALL_TIMEOUT_MS }: { timeoutMs?: number } = {}): Promise<T> {
    if (this.closed) throw lost();
    const id = this.nextId++;
    const plain = utf8.encode(
      JSON.stringify(body === undefined ? { id, op } : { id, op, body }),
    );
    const reply = new Promise<T>((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new BleError("timeout", "The screen stopped answering."));
      }, timeoutMs);
      this.pending.set(id, { resolve: resolve as (b: unknown) => void, reject, timer });
    });
    try {
      for (const f of fragment(this.seal.seal(plain), this.t.mtu))
        await this.t.write("request", f);
    } catch {
      this.fail(lost());
    }
    return reply;
  }

  /** Status events, as provisioning moves. Returns an unsubscribe. */
  onStatus(listener: (e: StatusEvent) => void): () => void {
    return this.onEvent("status", (b) => listener(b as StatusEvent));
  }

  /** Events of one name (`status`, `wifi`), with their bodies. Returns an unsubscribe. */
  onEvent(event: string, listener: (body: unknown) => void): () => void {
    const entry = { event, fn: listener };
    this.listeners.add(entry);
    return () => this.listeners.delete(entry);
  }

  /** Whether the screen says it answers op (an older screen doesn't list any). */
  supports(op: string): boolean {
    return !!this.info.ops?.includes(op);
  }

  /** Whether the connection is still up. */
  get alive(): boolean {
    return !this.closed;
  }

  /** Called once if the connection drops. */
  onDisconnect(listener: () => void): () => void {
    this.dropped.add(listener);
    return () => this.dropped.delete(listener);
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    this.unsubscribe.forEach((u) => u());
    for (const p of this.pending.values()) {
      clearTimeout(p.timer);
      p.reject(lost());
    }
    this.pending.clear();
    this.t.close();
  }

  private onReply(value: Uint8Array) {
    let m: {
      id?: number;
      ok?: boolean;
      event?: string;
      body?: unknown;
      error?: { code: string; detail: string };
    };
    try {
      const rec = this.replies.add(value);
      if (!rec) return;
      m = JSON.parse(text.decode(this.open.open(rec)));
    } catch {
      // A record that doesn't open is an attack or a bug: never trust the rest.
      this.fail(
        new BleError(
          "tampered",
          "The connection to the screen wasn't secure, so it was closed.",
        ),
      );
      return;
    }
    if (m.event) {
      for (const l of [...this.listeners]) if (l.event === m.event) l.fn(m.body);
      return;
    }
    const p = m.id == null ? undefined : this.pending.get(m.id);
    if (!p) return;
    this.pending.delete(m.id!);
    clearTimeout(p.timer);
    if (m.ok) p.resolve(m.body);
    else
      p.reject(
        new BleError(
          m.error?.code ?? "failed",
          m.error?.detail || "The screen refused that.",
        ),
      );
  }

  private fail(err: Error) {
    if (this.closed) return;
    this.closed = true;
    this.unsubscribe.forEach((u) => u());
    for (const p of this.pending.values()) {
      clearTimeout(p.timer);
      p.reject(err);
    }
    this.pending.clear();
    this.t.close();
    for (const l of this.dropped) l();
  }
}
