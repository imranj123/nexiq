import { usePaletteRevision } from "@/theme/palette-revision";
import { useRouter } from "expo-router";
import { SetupHubView } from "@/components/setup-hub-view";

export default function SetupHubScreen() {
  usePaletteRevision();
  const router = useRouter();
  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/setup-hub-view.tsx`.
  return <SetupHubView onOpen={(href) => router.push(href as never)} />;
}
