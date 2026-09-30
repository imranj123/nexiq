import type { MediaLibrary } from "@/lib/use-media-library";

/**
 * The Content screen's view: the media library at one level — the top, with
 * its folders, or inside one folder. The route owns the data
 * (`useMediaLibrary`); each platform draws it in its own idiom
 * (`content-view.tsx`, and `ios/content-view.tsx` on iOS).
 */
export interface ContentViewProps {
  library: MediaLibrary;
  /** Set inside a folder; absent at the top level. */
  folderId?: string;
  onOpenFolder: (id: string) => void;
  onBack: () => void;
}
