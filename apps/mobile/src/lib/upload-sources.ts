import { File, Paths } from "expo-file-system";

import type { MediaAsset } from "@/lib/api";
import type { PickedFile } from "@/lib/media-upload";

// Which file on this phone each upload came from, so an item that failed to
// upload or to process can be sent again without picking it a second time,
// even after the app was closed. Kept in the documents directory, and pruned
// once an item is ready or gone. The picked file itself lives in the picker's
// cache, so a source is only offered while that file still exists.

const STORE = "upload-sources.json";

type Sources = Record<string, PickedFile>;

/** Where the sources are kept; tests replace it. */
export interface SourceStore {
  read(): string | undefined;
  write(text: string): void;
  exists(uri: string): boolean;
}

export const deviceStore: SourceStore = {
  read: () => {
    const file = new File(Paths.document, STORE);
    return file.exists ? file.textSync() : undefined;
  },
  write: (text) => {
    const file = new File(Paths.document, STORE);
    if (!file.exists) file.create();
    file.write(text);
  },
  exists: (uri) => new File(uri).exists,
};

function load(store: SourceStore): Sources {
  try {
    const parsed: unknown = JSON.parse(store.read() ?? "{}");
    return parsed && typeof parsed === "object" ? (parsed as Sources) : {};
  } catch {
    return {};
  }
}

function save(store: SourceStore, sources: Sources) {
  try {
    store.write(JSON.stringify(sources));
  } catch {
    // Losing a source only means picking the file again on a retry.
  }
}

/** Notes that `mediaId` is being uploaded from `file`. */
export function rememberSource(mediaId: string, file: PickedFile, store: SourceStore = deviceStore) {
  const sources = load(store);
  sources[mediaId] = { uri: file.uri, name: file.name, contentType: file.contentType, size: file.size };
  save(store, sources);
}

/** The file `mediaId` came from, while it is still on the phone. */
export function sourceFor(mediaId: string, store: SourceStore = deviceStore): PickedFile | undefined {
  const source = load(store)[mediaId];
  if (!source) return undefined;
  try {
    return store.exists(source.uri) ? source : undefined;
  } catch {
    return undefined;
  }
}

/** Forgets `mediaId`'s source: it was sent again, or deleted. */
export function forgetSource(mediaId: string, store: SourceStore = deviceStore) {
  const sources = load(store);
  if (!(mediaId in sources)) return;
  delete sources[mediaId];
  save(store, sources);
}

/** Keeps only the sources of items that may still need sending: not ready, not gone. */
export function pruneSources(assets: Pick<MediaAsset, "id" | "status">[], store: SourceStore = deviceStore) {
  const sources = load(store);
  const pending = new Set(assets.filter((asset) => asset.status !== "ready").map((asset) => asset.id));
  const kept = Object.fromEntries(Object.entries(sources).filter(([id]) => pending.has(id)));
  if (Object.keys(kept).length !== Object.keys(sources).length) save(store, kept);
}
