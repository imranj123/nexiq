// Reaching one of the organization's own screens over Bluetooth: its owner
// service (protocol/ble-setup.md, "Owner operations"). A claimed screen
// advertises only a rotating token under the organization's beacon key, so
// the phone resolves the token to the screen it wants, then presents an
// owner grant from the cloud. The phone needs internet for the grant.
import * as Device from "expo-device";
import { createOwnerGrant, getOrgBle, type OrgBle, type OwnerScope } from "@/lib/api";
import { ensureBluetooth } from "./permissions";
import { fromBase64, HANDSHAKE_RANDOM, resolveOwner } from "./protocol";
import { connectRadio, hasRadio, radioState, randomBytes, scanForOwned, scanForScreens } from "./radio";
import { BleError, readInfo, Session, type ScreenInfo } from "./session";

/** How long to listen for the screen's beacon. */
export const FIND_MS = 5_000;

let orgBle: Promise<OrgBle> | null = null;

/** The organization's beacon key, once per session. */
function beacon(): Promise<OrgBle> {
  if (!orgBle) {
    orgBle = getOrgBle().catch((err: unknown) => {
      orgBle = null;
      throw err;
    });
  }
  return orgBle;
}

/** Drops the cached beacon key: on signing out, or switching organization. */
export function forgetOrgBle(): void {
  orgBle = null;
}

/** Whether this phone could reach screens over Bluetooth at all. */
export function radioReady(): boolean {
  return hasRadio && radioState() === "poweredOn";
}

/** The radio id of the screen's beacon, heard within `timeout`. */
function hear(key: Uint8Array, deviceId: string, timeout: number, signal?: AbortSignal): Promise<string> {
  return new Promise((resolve, reject) => {
    let stop: (() => void) | null = null;
    const finish = (err: Error | null, id?: string) => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", aborted);
      stop?.();
      stop = null;
      if (err) reject(err);
      else resolve(id!);
    };
    const aborted = () => finish(new BleError("cancelled", "Cancelled."));
    const timer = setTimeout(
      () => finish(new BleError("not_nearby", "The screen isn't close enough. Bring your phone near it.")),
      timeout,
    );
    signal?.addEventListener("abort", aborted);
    try {
      stop = scanForOwned((f) => {
        // Version, flags, then the 8-byte token.
        const data = fromBase64(f.data || "");
        if (data.length < 10) return;
        if (resolveOwner(key, data.slice(2, 10), [deviceId])) finish(null, f.id);
      });
    } catch (err) {
      finish(err instanceof Error ? err : new BleError("radio", "Bluetooth isn't available."));
    }
  });
}

/**
 * Finds one of the organization's screens nearby and opens an authorized
 * session with it, for `scopes`. Rejects with a BleError: `unavailable`,
 * `off` (the organization turned Bluetooth access off), `not_nearby`,
 * `cancelled`, or what the connection or grant hit.
 */
export async function findOwnedScreen(
  deviceId: string,
  { timeout = FIND_MS, scopes, signal }: { timeout?: number; scopes: OwnerScope[]; signal?: AbortSignal },
): Promise<Session> {
  if (!radioReady()) throw new BleError("unavailable", "Bluetooth is off.");
  const ble = await beacon();
  if (!ble.owner_service) throw new BleError("off", "Your organization has Bluetooth access to screens turned off.");
  const radioId = await hear(fromBase64(ble.beacon_key), deviceId, timeout, signal);
  const t = await connectRadio(radioId);
  try {
    if (t.service !== "owner") throw new BleError("bad_info", "That isn't this screen.");
    const info = await readInfo(t);
    if (info.device_id !== deviceId) throw new BleError("bad_info", "That isn't this screen.");
    const grant = createOwnerGrant(deviceId, info.setup_nonce, scopes);
    const s = await Session.start(t, randomBytes(HANDSHAKE_RANDOM), Device.deviceName ?? undefined, info);
    try {
      await s.call("grant", { grant: (await grant).grant });
    } catch (err) {
      s.close();
      throw err;
    }
    if (signal?.aborted) {
      s.close();
      throw new BleError("cancelled", "Cancelled.");
    }
    return s;
  } catch (err) {
    t.close();
    throw err;
  }
}

/**
 * Connects only to the requested organization's rotating owner beacon,
 * asking for the Bluetooth permission first (an explicit action), and
 * presents an owner grant for `scopes` (Wi-Fi by default). Management
 * approval, when the screen asks for it, is the caller's: `ble/management.ts`
 * after the owner confirms the change.
 */
export async function connectOwner(
  device: string,
  signal: AbortSignal,
  scopes: OwnerScope[] = ["wifi"],
): Promise<{ session: Session; info: ScreenInfo }> {
  const config = await beacon();
  if (!config.owner_service)
    throw new Error("Bluetooth management is disabled for this organization.");
  if (!(await ensureBluetooth()))
    throw new Error("Allow Bluetooth to find this screen.");
  if (signal.aborted) throw new Error("Connection cancelled.");
  const key = fromBase64(config.beacon_key);
  const id = await new Promise<string>((resolve, reject) => {
    let stop = () => {};
    let finished = false;
    const finish = (value?: string) => {
      if (finished) return;
      finished = true;
      stop();
      clearTimeout(timer);
      signal.removeEventListener("abort", abort);
      if (value) resolve(value);
      else
        reject(
          new Error(
            signal.aborted
              ? "Connection cancelled."
              : "Couldn't find this screen. Move closer and try again.",
          ),
        );
    };
    const abort = () => finish();
    const timer = setTimeout(abort, 20_000);
    signal.addEventListener("abort", abort, { once: true });
    try {
      stop = scanForScreens(
        (found) => {
          try {
            const data = fromBase64(found.data);
            if (
              data.length === 10 &&
              data[0] === 1 &&
              resolveOwner(key, data.slice(2), [device]) === device
            )
              finish(found.id);
          } catch {
            /* Ignore an unrelated or malformed advertisement. */
          }
        },
        abort,
        "owner",
      );
      if (finished) stop();
    } catch {
      finish();
    }
  });
  const transport = await connectRadio(id);
  const close = () => transport.close();
  signal.addEventListener("abort", close, { once: true });
  try {
    if (signal.aborted || transport.service !== "owner")
      throw new Error("This screen's owner service is unavailable.");
    const info = await readInfo(transport);
    if (info.device_id !== device || !info.claimed)
      throw new Error("That is a different screen. Try again nearby.");
    const session = await Session.start(
      transport,
      randomBytes(HANDSHAKE_RANDOM),
      "NEXIQ",
      info,
    );
    const grant = await createOwnerGrant(device, info.setup_nonce, scopes);
    if (signal.aborted) throw new Error("Connection cancelled.");
    await session.call("grant", { grant: grant.grant });
    return { session, info };
  } catch (err) {
    transport.close();
    signal.removeEventListener("abort", close);
    throw err;
  }
}
