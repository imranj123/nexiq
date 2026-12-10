import { usePaletteRevision } from "@/theme/palette-revision";
import { AppTabs } from "@/components/app-tabs";
import { useAuth } from "@/lib/auth";

// Each platform draws its own tab bar; on iOS Metro resolves this import to
// `components/ios/app-tabs.tsx` (see metro.config.js).
//
// Keyed by organization: switching remounts the tabs once, so every screen
// loads the new organization's data. (Switching used to replace the
// Organizations screen with a second set of tabs, and Setup then opened two
// sheets, one from each.)
export default function TabsLayout() {
  usePaletteRevision();
  const { session } = useAuth();
  return <AppTabs key={session?.org?.slug ?? ""} />;
}
