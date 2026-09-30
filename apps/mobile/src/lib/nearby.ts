// "A NEXIQ screen is nearby": notifications for new screens close by, while
// the app is closed (ADR 0018). The radio keeps scanning in the background
// (modules/nexiq-ble) and posts them natively, since JavaScript isn't running
// then. Opt-in, from More, for people who can add screens.
import { hasRadio, radio } from "../../modules/nexiq-ble";
import { ensureBluetooth } from "@/lib/ble/permissions";

/** Roles that may set a screen up (the setup-grant endpoint wants admin). */
const CAN_ADD = new Set(["owner", "admin"]);

/** Whether to offer the setting to someone with this role. */
export function canNotifyNearby(role?: string): boolean {
  return hasRadio && !!role && CAN_ADD.has(role);
}

export function nearbyNotifications(): boolean {
  return hasRadio && radio.nearbyNotifications();
}

/** Turns them on (asking for Bluetooth and notifications) or off; resolves the new state. */
export async function setNearbyNotifications(on: boolean): Promise<boolean> {
  if (!hasRadio) return false;
  if (on && !(await ensureBluetooth({ notifications: true }))) {
    await radio.setNearbyNotifications(false);
    return false;
  }
  return radio.setNearbyNotifications(on);
}

/**
 * Picks the background scan up again after a launch, while signed in: iOS
 * keeps it only for a central that was created in this process.
 */
export function resumeNearbyNotifications(): void {
  if (nearbyNotifications()) void radio.setNearbyNotifications(true).catch(() => {});
}

/** Signing out stops them: they're only for members who can add screens. */
export function stopNearbyNotifications(): void {
  if (nearbyNotifications()) void radio.setNearbyNotifications(false).catch(() => {});
}
