import { usePaletteRevision } from "@/theme/palette-revision";
import { useLocalSearchParams, useRouter } from "expo-router";
import { ContentView } from "@/components/content-view";
import { useMediaLibrary } from "@/lib/use-media-library";

/** One folder of the media library. */
export default function ContentFolderScreen() {
  usePaletteRevision();
  const router = useRouter();
  const { folder } = useLocalSearchParams<{ folder: string }>();
  const library = useMediaLibrary(folder);
  return (
    <ContentView
      library={library}
      folderId={folder}
      onOpenFolder={(id) => router.push({ pathname: "/(app)/content/[folder]", params: { folder: id } })}
      onBack={router.back}
    />
  );
}
