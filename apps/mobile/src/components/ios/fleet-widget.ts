import type { WidgetScreen } from "../../../modules/nexiq-widget";
import FleetWidget from "./widgets/fleet-widget";

export type { WidgetScreen };

/**
 * Hands the iOS Home and Lock Screen widget what the Fleet screen just loaded.
 * The widget cannot fetch on its own, so this snapshot — and the time it was
 * taken, which the widget shows — is all it knows.
 */
export function publishFleetSnapshot(screens: WidgetScreen[]): void {
  FleetWidget.updateSnapshot({ updatedAt: Date.now(), devices: screens, signedOut: false });
}

/**
 * Tells the widget nobody is signed in, so it says so instead of showing the
 * last fleet it saw. Called on sign-out and when the app starts signed out.
 */
export function clearFleetSnapshot(): void {
  FleetWidget.updateSnapshot({ updatedAt: Date.now(), devices: [], signedOut: true });
}
