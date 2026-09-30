import { requireOptionalNativeModule } from "expo-modules-core";

/** One screen as the widget draws it — already flattened, so Kotlin renders
 *  rather than derives. */
export type WidgetScreen = {
  id: string;
  name: string;
  online: boolean;
  /** Second line, e.g. the playlist name. */
  meta: string;
};

type Native = {
  setSnapshot: (json: string) => void;
};

/** Android-only. Absent everywhere else, so every call below no-ops. */
const native = requireOptionalNativeModule<Native>("NexiqWidget");

export function setFleetSnapshot(screens: WidgetScreen[]): void {
  native?.setSnapshot(
    JSON.stringify({ updatedAt: Date.now(), devices: screens }),
  );
}
