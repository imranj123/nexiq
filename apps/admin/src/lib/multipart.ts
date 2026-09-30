// Uploads a file straight to storage in parts: the API hands out a signed
// URL per part (in batches), the browser PUTs each (four at a time, retried,
// signed again when a URL expired), and the API checks the parts' sizes and
// ETags when told the upload is complete. Nothing passes through the API's
// own servers. Media and OS release bundles both upload this way.

/** Sends one part and returns its ETag. */
export type PutPart = (
  url: string,
  body: Blob,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
) => Promise<string>;

export type PartUploadOptions = {
  /** Parts in flight at once. */
  concurrency?: number;
  /** Tries per part before the upload fails. */
  tries?: number;
  signal?: AbortSignal;
  onProgress?: (sent: number, total: number) => void;
  /** Tests replace the network. */
  putPart?: PutPart;
  /** Tests skip the waits between tries. */
  backoff?: (attempt: number) => number;
};

type PartURL = { number: number; url: string; size: number };

/** How an upload is started, signed, completed and dropped on the API. */
export type PartAPI<T> = {
  start: () => Promise<{ id: string; part_size: number; part_count: number; parts: PartURL[] }>;
  sign: (id: string, from: number, to: number) => Promise<{ parts: PartURL[] }>;
  complete: (id: string, parts: { number: number; etag: string }[]) => Promise<T>;
  abort?: (id: string) => Promise<unknown>;
};

export class UploadCancelled extends Error {
  constructor() {
    super("Upload cancelled");
    this.name = "UploadCancelled";
  }
}

export class PartError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "PartError";
  }
}

const SIGN_BATCH = 100;

/** PUTs a part with XMLHttpRequest, which (unlike fetch) reports upload progress. */
export const xhrPutPart: PutPart = (url, body, onProgress, signal) =>
  new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.upload.onprogress = (e) => onProgress(e.loaded);
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        const etag = xhr.getResponseHeader("ETag");
        if (etag) resolve(etag);
        else reject(new PartError(0, "The storage server hid the part's ETag (check its CORS)."));
      } else reject(new PartError(xhr.status, `The part was refused (${xhr.status}).`));
    };
    xhr.onerror = () => reject(new PartError(0, "The network dropped the part."));
    const abort = () => xhr.abort();
    xhr.onabort = () => reject(new UploadCancelled());
    signal.addEventListener("abort", abort, { once: true });
    xhr.send(body);
  });

const wait = (ms: number, signal: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    if (signal.aborted) return reject(new UploadCancelled());
    const t = setTimeout(resolve, ms);
    signal.addEventListener(
      "abort",
      () => {
        clearTimeout(t);
        reject(new UploadCancelled());
      },
      { once: true },
    );
  });

/**
 * Uploads file through api and returns what completing it answers. On
 * failure or cancel the upload is aborted so its parts don't linger.
 */
export async function uploadInParts<T>(
  file: Blob,
  api: PartAPI<T>,
  opts: PartUploadOptions,
): Promise<T> {
  const {
    concurrency = 4,
    tries = 4,
    putPart = xhrPutPart,
    backoff = (n) => Math.min(1000 * 2 ** n, 15_000),
  } = opts;
  const local = new AbortController();
  const signal = local.signal;
  const cancel = () => local.abort();
  if (opts.signal?.aborted) throw new UploadCancelled();
  opts.signal?.addEventListener("abort", cancel, { once: true });

  const up = await api.start();
  const urls = new Map<number, PartURL>(up.parts.map((p) => [p.number, p]));
  const signing = new Map<number, Promise<void>>();
  const etags = new Map<number, string>();
  const sent = new Map<number, number>();
  const report = () => {
    let n = 0;
    for (const v of sent.values()) n += v;
    opts.onProgress?.(Math.min(n, file.size), file.size);
  };

  // Signs the batch holding part n, once however many workers need it.
  const sign = (n: number, fresh = false) => {
    const batch = Math.floor((n - 1) / SIGN_BATCH);
    if (fresh) signing.delete(batch);
    let p = signing.get(batch);
    if (!p) {
      const from = batch * SIGN_BATCH + 1;
      const to = Math.min(from + SIGN_BATCH - 1, up.part_count);
      p = api.sign(up.id, from, to).then((r) => {
        for (const part of r.parts) urls.set(part.number, part);
      });
      signing.set(batch, p);
      p.catch(() => signing.delete(batch));
    }
    return p;
  };

  const send = async (n: number) => {
    const start = (n - 1) * up.part_size;
    const body = file.slice(start, Math.min(start + up.part_size, file.size));
    for (let attempt = 0; ; attempt++) {
      if (signal.aborted) throw new UploadCancelled();
      if (!urls.has(n)) await sign(n);
      try {
        const etag = await putPart(
          urls.get(n)!.url,
          body,
          (bytes) => {
            sent.set(n, bytes);
            report();
          },
          signal,
        );
        sent.set(n, body.size);
        report();
        etags.set(n, etag);
        return;
      } catch (e) {
        if (e instanceof UploadCancelled || signal.aborted) throw new UploadCancelled();
        sent.set(n, 0);
        report();
        if (attempt + 1 >= tries) throw e;
        // An expired or refused URL: sign it again.
        if (e instanceof PartError && (e.status === 403 || e.status === 400)) {
          urls.delete(n);
          await sign(n, true);
        }
        await wait(backoff(attempt), signal);
      }
    }
  };

  try {
    let next = 1;
    const worker = async () => {
      while (next <= up.part_count) {
        const n = next++;
        await send(n);
      }
    };
    report();
    await Promise.all(
      Array.from({ length: Math.min(concurrency, up.part_count) }, () =>
        worker().catch((e) => {
          // One failed part stops the rest.
          local.abort();
          throw e;
        }),
      ),
    );
    return await api.complete(
      up.id,
      Array.from({ length: up.part_count }, (_, i) => ({ number: i + 1, etag: etags.get(i + 1)! })),
    );
  } catch (e) {
    if (api.abort) void api.abort(up.id).catch(() => undefined);
    if (opts.signal?.aborted) throw new UploadCancelled();
    throw e;
  } finally {
    opts.signal?.removeEventListener("abort", cancel);
  }
}
