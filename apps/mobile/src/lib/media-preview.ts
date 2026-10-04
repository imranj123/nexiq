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
/**
 * The preview to show, given the one on screen and the one a reload brought.
 *
 * The cloud signs every media URL afresh on each read, so a library that polls
 * would hand the image loader a new URL for the same file every few seconds,
 * and each image would blank and load again. The URL on screen is kept while
 * it names the same file and has a while to run; a new file, or one about to
 * expire, takes the new URL.
 */
export function steadyPreview(shown: string | undefined, next: string | undefined, now = Date.now()): string | undefined {
  if (!shown || !next || shown === next) return next;
  const a = parsed(shown);
  const b = parsed(next);
  if (!a || !b || a.origin + a.pathname !== b.origin + b.pathname) return next;
  const until = expiresAt(a);
  return until !== undefined && until - now > KEEP_MARGIN_MS ? shown : next;
}

/** A kept URL is replaced this long before it expires. */
const KEEP_MARGIN_MS = 5 * 60_000;

function parsed(url: string): URL | undefined {
  try {
    return new URL(url);
  } catch {
    return undefined;
  }
}

/** When an S3 presigned URL stops working, from X-Amz-Date and X-Amz-Expires. */
function expiresAt(url: URL): number | undefined {
  const date = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z$/.exec(url.searchParams.get("X-Amz-Date") ?? "");
  const seconds = Number(url.searchParams.get("X-Amz-Expires"));
  if (!date || !Number.isFinite(seconds) || seconds <= 0) return undefined;
  const [, y, mo, d, h, mi, s] = date.map(Number);
  return Date.UTC(y, mo - 1, d, h, mi, s) + seconds * 1000;
}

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
