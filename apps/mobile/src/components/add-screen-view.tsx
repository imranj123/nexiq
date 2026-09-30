import { Redirect } from "expo-router";
import type { AddScreenViewProps } from "./add-screen-view-types";

/**
 * Android (and web) add screens from the Setup tab, whose steps are their own
 * screens; this sheet is iOS's (`ios/add-screen-view.tsx`). Should anything
 * open it here, it goes to the Setup tab instead.
 */
export function AddScreenView(_props: AddScreenViewProps) {
  return <Redirect href="/(app)/(tabs)/setup" />;
}
