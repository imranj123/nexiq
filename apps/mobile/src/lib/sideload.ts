import { Directory, File, Paths } from "expo-file-system";

import {
  getSideload,
  installSideload,
  putSideloadChunk,
  startSideload,
  type ScreenOtaStatus,
  type Sideload,
} from "@/lib/api";

// Carrying an update to a screen that can't reach the cloud. While online,
// the phone downloads the bundle the cloud offers for the screen
// (`download_url` on GET /v1/devices/{id}/update). On the screen's setup
// network it sends it in chunks (4 MiB, in order). The setup network drops
// often (the phone wanders off, the screen's Wi-Fi hiccups), so after any
// failure the phone asks the screen what arrived and carries on from there;
// nothing is sent twice and nothing installs until the whole file matches
// its checksum.

/** The bundle, as the cloud describes it. */
export interface Bundle {
  url: string;
  sha256: string;
  size: number;
  version: string;
}

/** Moves the bytes; tests replace it. */
export interface SideloadIO {
  /** Downloads url to a local file and returns its uri. */
  download(url: string, name: string): Promise<string>;
  /** `length` bytes of the file at `uri`, from `start`. */
  readPart(uri: string, start: number, length: number): Promise<ArrayBuffer>;
  start: typeof startSideload;
  get: typeof getSideload;
  put: typeof putSideloadChunk;
  install: typeof installSideload;
}

export const deviceSideloadIO: SideloadIO = {
  async download(url, name) {
    const dir = new Directory(Paths.cache, "bundles");
    if (!dir.exists) dir.create({ intermediates: true });
    const dest = new File(dir, name);
    if (dest.exists) dest.delete();
    const file = await File.downloadFileAsync(url, dest);
    return file.uri;
  },
  async readPart(uri, start, length) {
    const handle = new File(uri).open();
    try {
      handle.offset = start;
      const bytes = await handle.readBytes(length);
      return bytes.buffer as ArrayBuffer;
    } finally {
      handle.close();
    }
  },
  start: startSideload,
  get: getSideload,
  put: putSideloadChunk,
  install: installSideload,
};

export interface CarryOptions {
  io?: SideloadIO;
  /** Consecutive failures before giving up. */
  tries?: number;
  /** Waits between tries; tests skip them. */
  backoff?: (attempt: number) => number;
  onProgress?: (sent: number, total: number) => void;
  signal?: AbortSignal;
}

export class SideloadCancelled extends Error {
  constructor() {
    super("Cancelled");
    this.name = "SideloadCancelled";
  }
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Sends the bundle at `uri` to the screen (a session `token` from its
 * setup API) and has it installed. Resumes wherever the screen says it got
 * to, for as long as failures don't come `tries` times in a row.
 */
export async function carryBundle(
  token: string,
  uri: string,
  bundle: Omit<Bundle, "url">,
  opts: CarryOptions = {},
): Promise<ScreenOtaStatus> {
  const io = opts.io ?? deviceSideloadIO;
  const tries = opts.tries ?? 6;
  const backoff = opts.backoff ?? ((n: number) => Math.min(1000 * 2 ** n, 15_000));
  let failures = 0;
  const retry = async (err: unknown) => {
    failures++;
    if (failures >= tries) throw err;
    await sleep(backoff(failures - 1));
  };

  let up: Sideload | null = null;
  while (!up) {
    if (opts.signal?.aborted) throw new SideloadCancelled();
    try {
      up = await io.start(token, { sha256: bundle.sha256, size: bundle.size, version: bundle.version });
    } catch (err) {
      await retry(err);
    }
  }
  opts.onProgress?.(up.received_bytes, up.size);

  while (up.received_bytes < up.size) {
    if (opts.signal?.aborted) throw new SideloadCancelled();
    const n = up.next_chunk;
    const start = n * up.chunk_size;
    try {
      const body = await io.readPart(uri, start, Math.min(up.chunk_size, up.size - start));
      up = await io.put(token, up.id, n, body);
      failures = 0;
      opts.onProgress?.(up.received_bytes, up.size);
    } catch (err) {
      await retry(err);
      // Ask what arrived: the answer to the last chunk may have been lost.
      try {
        up = await io.get(token, up.id);
      } catch {
        // Still unreachable: the next round tries again.
      }
    }
  }

  for (;;) {
    try {
      return await io.install(token, up.id);
    } catch (err) {
      await retry(err);
    }
  }
}
