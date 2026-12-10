import { usePaletteRevision } from "@/theme/palette-revision";
import { useRouter } from "expo-router";
import { ContentView } from "@/components/content-view";
import { useMediaLibrary } from "@/lib/use-media-library";

/** The media library's top level: folders, then what isn't in one. */
export default function ContentScreen() {
  usePaletteRevision();
  const router = useRouter();
  const library = useMediaLibrary();
  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/content-view.tsx`.
  return (
    <ContentView
      library={library}
      onOpenFolder={(id) => router.push({ pathname: "/(app)/content/[folder]", params: { folder: id } })}
      onBack={router.back}
    />
  );
}
