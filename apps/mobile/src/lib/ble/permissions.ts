import { radio } from "../../../modules/nexiq-ble";
// Runtime permissions for Bluetooth. iOS asks by itself the first time the
// radio is used; Android 12+ needs BLUETOOTH_SCAN and BLUETOOTH_CONNECT
// granted first (and before 12, location, which scanning needed then).
import { PermissionsAndroid, Platform, type Permission } from "react-native";

function wanted(notifications: boolean): Permission[] {
  const P = PermissionsAndroid.PERMISSIONS;
  const v = Number(Platform.Version);
  const out: Permission[] = v >= 31 ? [P.BLUETOOTH_SCAN, P.BLUETOOTH_CONNECT] : [P.ACCESS_FINE_LOCATION];
  if (notifications && v >= 33) out.push(P.POST_NOTIFICATIONS);
  return out;
}

/** Asks for what the radio needs; resolves whether all of it was granted. */
export async function ensureBluetooth(opts: { notifications?: boolean } = {}): Promise<boolean> {
  if (Platform.OS !== "android") return true;
  const asked = wanted(opts.notifications ?? false);
  const got = await PermissionsAndroid.requestMultiple(asked);
  return asked.every((p) => got[p] === PermissionsAndroid.RESULTS.GRANTED);
}

/** Whether the radio may already be used, without asking. */
export async function hasBluetooth(): Promise<boolean> {
  if (Platform.OS !== "android") return true;
  const got = await Promise.all(wanted(false).map((p) => PermissionsAndroid.check(p)));
  return got.every(Boolean);
}

/** Check only; foreground discovery must not surprise people with prompts. */
export async function hasBluetoothPermission(): Promise<boolean> {
  if (Platform.OS === "ios") return radio.bluetoothAuthorized();
  if (Platform.OS !== "android") return false;
  return hasBluetooth();
}
