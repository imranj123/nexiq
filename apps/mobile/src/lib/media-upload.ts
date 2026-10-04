import { File } from "expo-file-system";

import {
  abortMediaUpload,
  completeMediaUpload,
  createMediaUpload,
  signMediaUploadParts,
  type MediaAsset,
  type MediaUploadStart,
} from "@/lib/api";

// Sends a picked file straight to the media bucket in parts: the cloud signs
// a URL per part, the phone PUTs each (four at a time) from the file on disk,
// never holding more than those parts in memory, and the cloud checks every
// part's ETag before the media worker takes the file. A failed upload keeps
// what arrived: `run` again sends only the missing parts, for as long as the
// cloud keeps the upload (a day).

/** Moves the bytes; tests replace it. */
export interface UploadIO {
  /** `length` bytes of the file at `uri`, from `start`. */
  readPart(uri: string, start: number, length: number): Promise<ArrayBuffer>;
  /** PUTs one part and returns its ETag. */
  putPart(url: string, body: ArrayBuffer, signal: AbortSignal): Promise<string>;
  /** The file's size on disk, or 0 when it can't be read. */
  size(uri: string): number;
}

export const deviceIO: UploadIO = {
  async readPart(uri, start, length) {
    const handle = new File(uri).open();
    try {
      handle.offset = start;
      const bytes = await handle.readBytes(length);
      // Just these bytes: the view's buffer can be larger than the part.
      return bytes.byteOffset === 0 && bytes.byteLength === bytes.buffer.byteLength
        ? bytes.buffer
        : bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength);
    } finally {
      handle.close();
    }
  },
  async putPart(url, body, signal) {
    const res = await fetch(url, { method: "PUT", body, signal });
    if (!res.ok) {
      const detail = (await res.text()).replace(/\s+/g, " ").trim().slice(0, 180);
      throw new PartError(
        res.status,
        detail || `The storage server refused a part (${res.status}).`,
      );
    }
    const etag = res.headers.get("ETag");
    if (!etag) throw new PartError(0, "The storage server didn't return the part's ETag.");
    return etag;
  },
  size: (uri) => new File(uri).size ?? 0,
};

/** A part that did not arrive. The message is the storage server's own reply. */
export class PartError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "PartError";
  }
}

export class UploadCancelled extends Error {
  constructor() {
    super("Upload cancelled");
    this.name = "UploadCancelled";
  }
}

export interface PickedFile {
  uri: string;
  name: string;
  contentType: string;
  size?: number;
}

export interface UploadOptions {
  folderId?: string;
  tags?: string[];
  concurrency?: number;
  tries?: number;
  io?: UploadIO;
  onProgress?: (sent: number, total: number) => void;
  /** Tests skip the waits between tries. */
  backoff?: (attempt: number) => number;
}

const SIGN_BATCH = 100;

export class MediaUpload {
  private upload?: MediaUploadStart;
  private readonly urls = new Map<number, string>();
  private readonly etags = new Map<number, string>();
  private controller?: AbortController;
  readonly size: number;
  /** Told whenever a part arrives. */
  listener?: (sent: number, total: number) => void;

  constructor(
    readonly file: PickedFile,
    private readonly opts: UploadOptions = {},
  ) {
    // The file on disk, not the picker's fileSize: with `quality` set the
    // picker sends a re-encoded copy, and fileSize can be the original's.
    const onDisk = (opts.io ?? deviceIO).size(file.uri);
    this.size = onDisk > 0 ? onDisk : (file.size ?? 0);
  }

  /** The media asset, once the cloud has it. */
  get media(): MediaAsset | undefined {
    return this.upload?.media;
  }

  get sent(): number {
    if (!this.upload) return 0;
    let n = 0;
    for (const part of this.etags.keys()) n += this.partLength(part);
    return n;
  }

  /** Sends what is missing and completes the upload. */
  async run(): Promise<MediaAsset> {
    const io = this.opts.io ?? deviceIO;
    const tries = this.opts.tries ?? 4;
    const backoff = this.opts.backoff ?? ((n: number) => Math.min(1000 * 2 ** n, 15_000));
    const controller = new AbortController();
    this.controller = controller;
    const signal = controller.signal;

    if (!this.upload) {
      const up = await createMediaUpload({
        name: this.file.name,
        content_type: this.file.contentType,
        size: this.size,
        folder_id: this.opts.folderId,
        tags: this.opts.tags,
      });
      this.upload = up;
      for (const p of up.parts) this.urls.set(p.number, p.url);
    }
    const up = this.upload;
    const report = () => {
      this.opts.onProgress?.(this.sent, this.size);
      this.listener?.(this.sent, this.size);
    };
    report();

    const sign = async (n: number) => {
      const from = Math.floor((n - 1) / SIGN_BATCH) * SIGN_BATCH + 1;
      const to = Math.min(from + SIGN_BATCH - 1, up.part_count);
      const signed = await signMediaUploadParts(up.id, from, to);
      for (const p of signed) this.urls.set(p.number, p.url);
    };
    let signing: Promise<void> | undefined;

    const send = async (n: number) => {
      const start = (n - 1) * up.part_size;
      const body = await io.readPart(this.file.uri, start, this.partLength(n));
      for (let attempt = 0; ; attempt++) {
        if (signal.aborted) throw new UploadCancelled();
        if (!this.urls.has(n)) {
          signing ??= sign(n).finally(() => (signing = undefined));
          await signing;
        }
        try {
          this.etags.set(n, await io.putPart(this.urls.get(n)!, body, signal));
          report();
          return;
        } catch (e) {
          if (signal.aborted) throw new UploadCancelled();
          if (attempt + 1 >= tries) throw e;
          if (e instanceof PartError && (e.status === 403 || e.status === 400)) this.urls.delete(n);
          await new Promise((r) => setTimeout(r, backoff(attempt)));
        }
      }
    };

    const missing = Array.from({ length: up.part_count }, (_, i) => i + 1).filter((n) => !this.etags.has(n));
    let next = 0;
    const worker = async () => {
      while (next < missing.length) await send(missing[next++]);
    };
    await Promise.all(
      Array.from({ length: Math.min(this.opts.concurrency ?? 4, missing.length) }, () =>
        worker().catch((e) => {
          controller.abort();
          throw e;
        }),
      ),
    );
    const media = await completeMediaUpload(
      up.id,
      Array.from({ length: up.part_count }, (_, i) => ({ number: i + 1, etag: this.etags.get(i + 1)! })),
    );
    this.upload = { ...up, media };
    return media;
  }

  /** Stops sending, and drops the upload in the cloud. */
  async cancel(): Promise<void> {
    this.controller?.abort();
    if (this.upload) await abortMediaUpload(this.upload.id).catch(() => undefined);
  }

  private partLength(n: number): number {
    const size = this.upload?.part_size ?? 0;
    return Math.min(size, this.size - (n - 1) * size);
  }
}

/** A picked asset's type, from the picker or its name. */
export function pickedType(name: string, mimeType?: string | null, video = false): string {
  if (mimeType) return mimeType;
  const ext = name.split(".").pop()?.toLowerCase();
  const known: Record<string, string> = {
    mp4: "video/mp4",
    m4v: "video/mp4",
    mov: "video/quicktime",
    jpg: "image/jpeg",
    jpeg: "image/jpeg",
    png: "image/png",
    heic: "image/heic",
    webp: "image/webp",
    gif: "image/gif",
  };
  return (ext && known[ext]) || (video ? "video/mp4" : "image/jpeg");
}
