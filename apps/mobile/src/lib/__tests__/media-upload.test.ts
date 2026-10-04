import { beforeEach, describe, expect, it, jest } from "@jest/globals";

import type { UploadIO } from "../media-upload";

// The phone uploads a picked file in parts straight to storage: parts read
// from disk, four at a time, a failed part tried again (signed again when its
// URL expired), and a stopped upload resumed later with only what is missing.

jest.mock("expo-constants", () => ({
  __esModule: true,
  default: { expoConfig: { extra: { cloudApiUrl: "http://cloud.test" } } },
}));
jest.mock("expo-secure-store", () => ({
  setItemAsync: async () => undefined,
  getItemAsync: async () => null,
  deleteItemAsync: async () => undefined,
}));
jest.mock("expo-file-system", () => ({ File: class {} }));

const MB = 1024 * 1024;
const media = {
  id: "med_1",
  name: "Promo",
  kind: "video",
  status: "uploading",
  folder_id: null,
  renditions: [],
  tags: [],
  url: "",
  version: 1,
};

type Call = { method: string; path: string; body?: unknown };
let calls: Call[];

/** The cloud's upload API, for a file of `size` in parts of `partSize`. */
function cloud(size: number, partSize: number, signed: number) {
  const count = Math.ceil(size / partSize);
  const part = (n: number) => ({
    number: n,
    size: Math.min(partSize, size - (n - 1) * partSize),
    url: `https://bucket.test/p${n}`,
  });
  globalThis.fetch = jest.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const req = input instanceof Request ? input : new Request(input, init);
    const path = new URL(req.url).pathname;
    const text = req.method === "GET" || req.method === "DELETE" ? "" : await req.text();
    const body = text ? JSON.parse(text) : undefined;
    calls.push({ method: req.method, path, body });
    const json = (status: number, b: unknown) =>
      new Response(JSON.stringify(b), { status, headers: { "Content-Type": "application/json" } });
    if (path === "/v1/media/uploads") {
      return json(201, {
        id: "upl_1",
        media,
        part_size: partSize,
        part_count: count,
        expires_at: "2026-09-28T00:00:00Z",
        parts: Array.from({ length: Math.min(signed, count) }, (_, i) => part(i + 1)),
      });
    }
    if (path === "/v1/media/uploads/upl_1/parts") {
      const { from, to } = body as { from: number; to: number };
      return json(200, { parts: Array.from({ length: to - from + 1 }, (_, i) => part(from + i)) });
    }
    if (path === "/v1/media/uploads/upl_1/complete") return json(200, { ...media, status: "processing" });
    if (path === "/v1/media/uploads/upl_1" && req.method === "DELETE") return new Response(null, { status: 204 });
    throw new Error(`unexpected ${req.method} ${path}`);
  }) as typeof fetch;
}

/** Disk and bucket in memory; `fail` decides whether a PUT fails. */
function fakeIO(fail: (n: number, attempt: number) => Error | undefined = () => undefined) {
  const reads: [number, number][] = [];
  const puts = new Map<number, number>();
  let inFlight = 0;
  let most = 0;
  const io: UploadIO = {
    async readPart(_uri, start, length) {
      reads.push([start, length]);
      return new ArrayBuffer(length);
    },
    async putPart(url, body) {
      const n = Number(/p(\d+)$/.exec(url)![1]);
      const attempt = (puts.get(n) ?? 0) + 1;
      puts.set(n, attempt);
      inFlight++;
      most = Math.max(most, inFlight);
      await new Promise((r) => setTimeout(r, 1));
      inFlight--;
      const err = fail(n, attempt);
      if (err) throw err;
      return `"e${n}-${body.byteLength}"`;
    },
    size: () => 0,
  };
  return { io, reads, puts, most: () => most };
}

function load(): typeof import("../media-upload") {
  let mod: typeof import("../media-upload") | undefined;
  jest.isolateModules(() => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports -- the API client captures fetch at load
    mod = require("../media-upload");
  });
  return mod!;
}

const file = (size: number) => ({ uri: "file:///promo.mp4", name: "Promo", contentType: "video/mp4", size });

beforeEach(() => {
  calls = [];
});

describe("MediaUpload", () => {
  it("reads and sends every part, four at a time, then completes with their ETags", async () => {
    cloud(20 * MB + 5, 2 * MB, 3);
    const { MediaUpload } = load();
    const disk = fakeIO();
    const progress: number[] = [];
    const up = new MediaUpload(file(20 * MB + 5), {
      folderId: "fld_1",
      tags: ["mobile"],
      io: disk.io,
      onProgress: (sent) => progress.push(sent),
    });
    const out = await up.run();

    expect(out.status).toBe("processing");
    expect(calls[0]).toEqual({
      method: "POST",
      path: "/v1/media/uploads",
      body: { name: "Promo", content_type: "video/mp4", size: 20 * MB + 5, folder_id: "fld_1", tags: ["mobile"] },
    });
    expect(disk.reads).toHaveLength(11);
    expect(disk.reads).toContainEqual([20 * MB, 5]);
    expect(disk.most()).toBe(4);
    // Parts past the first three were signed together, once.
    expect(calls.filter((c) => c.path.endsWith("/parts")).map((c) => c.body)).toEqual([{ from: 1, to: 11 }]);
    const complete = calls.find((c) => c.path.endsWith("/complete"))!.body as { parts: { number: number; etag: string }[] };
    expect(complete.parts).toHaveLength(11);
    expect(complete.parts[10]).toEqual({ number: 11, etag: '"e11-5"' });
    expect(progress.at(-1)).toBe(20 * MB + 5);
  });

  it("tries a failed part again, and signs an expired one again", async () => {
    cloud(3 * MB, MB, 3);
    const { MediaUpload, PartError } = load();
    const disk = fakeIO((n, attempt) =>
      attempt > 1 ? undefined : n === 2 ? new Error("network") : n === 3 ? new PartError(403, "expired") : undefined,
    );
    await new MediaUpload(file(3 * MB), { io: disk.io, backoff: () => 0 }).run();
    expect([...disk.puts.entries()].sort()).toEqual([
      [1, 1],
      [2, 2],
      [3, 2],
    ]);
    expect(calls.filter((c) => c.path.endsWith("/parts")).map((c) => c.body)).toEqual([{ from: 1, to: 3 }]);
  });

  it("resumes a stopped upload with only the parts that are missing", async () => {
    cloud(4 * MB, MB, 4);
    const { MediaUpload } = load();
    let offline = true;
    const disk = fakeIO((n) => (offline && n >= 3 ? new Error("offline") : undefined));
    const up = new MediaUpload(file(4 * MB), { io: disk.io, tries: 2, backoff: () => 0, concurrency: 1 });
    await expect(up.run()).rejects.toThrow("offline");
    expect(up.sent).toBe(2 * MB);
    expect(calls.some((c) => c.path.endsWith("/complete"))).toBe(false);

    offline = false;
    await up.run();
    // One upload, and parts 1 and 2 were not sent again.
    expect(calls.filter((c) => c.path === "/v1/media/uploads")).toHaveLength(1);
    expect(disk.puts.get(1)).toBe(1);
    expect(disk.puts.get(2)).toBe(1);
    expect(up.sent).toBe(4 * MB);
  });

  // With `quality` set the picker sends a re-encoded copy, and its fileSize
  // can be the original's: the cloud then refused "part 1 has 10672086 bytes;
  // it should have 1911564".
  it("announces the size of the file on disk, not the picker's", async () => {
    cloud(10 * MB + 3, 8 * MB, 2);
    const { MediaUpload } = load();
    const disk = fakeIO();
    const up = new MediaUpload(file(2 * MB), { io: { ...disk.io, size: () => 10 * MB + 3 } });
    await up.run();
    expect((calls[0].body as { size: number }).size).toBe(10 * MB + 3);
    expect(disk.reads).toEqual([
      [0, 8 * MB],
      [8 * MB, 2 * MB + 3],
    ]);
  });

  it("sends only a part's bytes when the read's buffer is larger", async () => {
    let mod: typeof import("../media-upload") | undefined;
    jest.isolateModules(() => {
      jest.doMock("expo-file-system", () => ({
        File: class {
          open() {
            return {
              offset: 0,
              readBytes: async (n: number) => new Uint8Array(new ArrayBuffer(n + 100), 10, n),
              close: () => undefined,
            };
          }
        },
      }));
      // eslint-disable-next-line @typescript-eslint/no-require-imports -- loads with the mock above
      mod = require("../media-upload");
    });
    const body = await mod!.deviceIO.readPart("file:///a.jpg", 0, 64);
    expect(body.byteLength).toBe(64);
  });

  it("cancels, which drops the upload in the cloud", async () => {
    cloud(2 * MB, MB, 2);
    const { MediaUpload, UploadCancelled } = load();
    let up: InstanceType<typeof MediaUpload>;
    const io: UploadIO = {
      readPart: async (_u, _s, length) => new ArrayBuffer(length),
      putPart: (_url, _body, signal) =>
        new Promise((_resolve, reject) => {
          void up.cancel();
          signal.addEventListener("abort", () => reject(new Error("aborted")));
        }),
      size: () => 0,
    };
    up = new MediaUpload(file(2 * MB), { io });
    await expect(up.run()).rejects.toBeInstanceOf(UploadCancelled);
    expect(calls.at(-1)).toEqual({ method: "DELETE", path: "/v1/media/uploads/upl_1", body: undefined });
  });

  it("names a type the picker left out", () => {
    const { pickedType } = load();
    expect(pickedType("clip.MOV")).toBe("video/quicktime");
    expect(pickedType("photo", null)).toBe("image/jpeg");
    expect(pickedType("clip", undefined, true)).toBe("video/mp4");
    expect(pickedType("x.png", "image/png")).toBe("image/png");
  });
});
