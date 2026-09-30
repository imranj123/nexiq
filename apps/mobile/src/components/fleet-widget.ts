import { setFleetSnapshot, type WidgetScreen } from "../../modules/nexiq-widget";

export type { WidgetScreen };

/**
 * Hands the home-screen widget what the Fleet screen just loaded, already
 * flattened to what it draws. Widgets can't call the API themselves.
 *
 * This is the Android (and web) side: the Glance widget in
 * `modules/nexiq-widget`. iOS feeds its WidgetKit widget instead
 * (`ios/fleet-widget.ts`).
 */
export function publishFleetSnapshot(screens: WidgetScreen[]): void {
  setFleetSnapshot(screens);
}

/**
 * Clears the widget when nobody is signed in. The Glance widget has no
 * signed-out state of its own; an empty fleet asks to open the app.
 */
export function clearFleetSnapshot(): void {
  setFleetSnapshot([]);
}
