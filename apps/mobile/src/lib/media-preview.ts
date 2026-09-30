import { Directory, File, Paths } from "expo-file-system";

const PREVIEW_DIR = "media-previews";
const DATA_URI = /^data:([^;,]+);base64,(.*)$/s;

/**
 * Turns a media URL into something the image loader can actually open.
 *
 * Jetpack Compose's loader handles `file`, `content`, `http` and `https` and
 * throws on anything else, so a `data:` URI — which is what an in-app upload
 * produces — can never render. Those are written once into the cache directory
 * and served from disk instead; every other URL is passed straight through.
 *
 * Returns `undefined` when there is nothing displayable, so callers can fall
 * back to a placeholder rather than showing a broken image.
 */
export function toPreviewUri(id: string, url?: string): string | undefined {
  if (!url) return undefined;
  if (!url.startsWith("data:")) return url;

  const match = DATA_URI.exec(url);
  if (!match) return undefined;
  const [, mimeType, base64] = match;
  if (!base64) return undefined;

  try {
    const directory = new Directory(Paths.cache, PREVIEW_DIR);
    if (!directory.exists) directory.create({ intermediates: true });

    const extension = mimeType.split("/")[1]?.replace(/[^a-z0-9]/gi, "") || "bin";
    const file = new File(directory, `${id}.${extension}`);
    if (!file.exists) {
      file.create();
      file.write(base64, { encoding: "base64" });
    }
    return file.uri;
  } catch {
    // A cache miss is not worth failing a list render over.
    return undefined;
  }
}
