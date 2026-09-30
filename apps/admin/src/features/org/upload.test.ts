import { HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { api, problem, server } from "@/test/server";
import { PartError, UploadCancelled, uploadMedia, type PutPart } from "./upload";

// The uploader sends parts straight to the bucket, four at a time, retries a
// part that fails (signing it again when its URL expired), and completes with
// every part's ETag, or aborts the upload when it gives up or is cancelled.

const MB = 1024 * 1024;

const media = {
  id: "med_1",
  name: "Promo",
  kind: "video",
  status: "uploading" as const,
  folder_id: null,
  renditions: [],
  tags: [],
  url: "",
  version: 1,
};

function fakeServer(size: number, partSize: number, signed: number) {
  const count = Math.ceil(size / partSize);
  const part = (n: number) => ({
    number: n,
    size: Math.min(partSize, size - (n - 1) * partSize),
    url: `https://bucket.test/p${n}?sig=1`,
  });
  const calls = {
    created: undefined as unknown,
    signed: [] as { from: number; to: number }[],
    completed: undefined as { parts: { number: number; etag: string }[] } | undefined,
    aborted: 0,
  };
  server.use(
    api(
      "post",
      "/v1/media/uploads",
      async (req) => {
        calls.created = await req.json();
        return {
          id: "upl_1",
          media,
          part_size: partSize,
          part_count: count,
          expires_at: "2026-09-28T00:00:00Z",
          parts: Array.from({ length: Math.min(signed, count) }, (_, i) => part(i + 1)),
        };
      },
      201,
    ),
    api("post", "/v1/media/uploads/{id}/parts", async (req) => {
      const body = (await req.json()) as { from: number; to: number };
      calls.signed.push(body);
      return {
        parts: Array.from({ length: body.to - body.from + 1 }, (_, i) => part(body.from + i)),
      };
    }),
    api("post", "/v1/media/uploads/{id}/complete", async (req) => {
      calls.completed = (await req.json()) as typeof calls.completed;
      return { ...media, status: "processing" as const };
    }),
    api("delete", "/v1/media/uploads/{id}", () => {
      calls.aborted++;
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return calls;
}

const num = (url: string) => Number(/\/p(\d+)\?/.exec(url)![1]);

const file = (size: number, name = "promo.mp4", type = "video/mp4") =>
  new File([new Uint8Array(size)], name, { type });

describe("uploadMedia", () => {
  it("sends every part, at most four at once, and completes with their ETags", async () => {
    const calls = fakeServer(20 * MB + 5, 2 * MB, 3);
    let inFlight = 0;
    let most = 0;
    const got = new Map<string, number>();
    const progress: number[] = [];
    const put: PutPart = async (url, body, onProgress) => {
      inFlight++;
      most = Math.max(most, inFlight);
      await new Promise((r) => setTimeout(r, 1));
      onProgress(body.size / 2);
      got.set(url, body.size);
      inFlight--;
      return `"etag-${num(url)}"`;
    };
    const out = await uploadMedia(file(20 * MB + 5), {
      name: "Promo",
      folderId: "fld_1",
      putPart: put,
      onProgress: (sent) => progress.push(sent),
    });

    expect(out.status).toBe("processing");
    expect(calls.created).toEqual({
      name: "Promo",
      content_type: "video/mp4",
      size: 20 * MB + 5,
      folder_id: "fld_1",
    });
    expect(got.size).toBe(11);
    expect(got.get("https://bucket.test/p11?sig=1")).toBe(5);
    expect(most).toBe(4);
    // The first three came with the upload; the rest were signed together.
    expect(calls.signed).toEqual([{ from: 1, to: 11 }]);
    expect(calls.completed?.parts).toHaveLength(11);
    expect(calls.completed?.parts[0]).toEqual({ number: 1, etag: '"etag-1"' });
    expect(progress.at(-1)).toBe(20 * MB + 5);
    expect(calls.aborted).toBe(0);
  });

  it("retries a failed part and signs an expired one again", async () => {
    const calls = fakeServer(3 * MB, MB, 3);
    const tries = new Map<number, number>();
    const put: PutPart = async (url) => {
      const n = num(url);
      const t = (tries.get(n) ?? 0) + 1;
      tries.set(n, t);
      if (n === 2 && t === 1) throw new PartError(0, "network");
      if (n === 3 && t === 1) throw new PartError(403, "expired");
      return `"e${n}"`;
    };
    await uploadMedia(file(3 * MB), { name: "Promo", putPart: put, backoff: () => 0 });
    expect(tries.get(1)).toBe(1);
    expect(tries.get(2)).toBe(2);
    expect(tries.get(3)).toBe(2);
    expect(calls.signed).toEqual([{ from: 1, to: 3 }]);
    expect(calls.completed?.parts.map((p) => p.etag)).toEqual(['"e1"', '"e2"', '"e3"']);
  });

  it("gives up after its tries, and aborts the upload", async () => {
    const calls = fakeServer(2 * MB, MB, 2);
    const put: PutPart = async (url) => {
      if (url.includes("p2")) throw new PartError(500, "The part was refused (500).");
      return '"ok"';
    };
    await expect(
      uploadMedia(file(2 * MB), { name: "Promo", putPart: put, tries: 3, backoff: () => 0 }),
    ).rejects.toThrow("The part was refused (500).");
    await Promise.resolve();
    expect(calls.completed).toBeUndefined();
    await expect.poll(() => calls.aborted).toBe(1);
  });

  it("stops when cancelled, and aborts the upload", async () => {
    const calls = fakeServer(8 * MB, MB, 8);
    const cancel = new AbortController();
    const put: PutPart = (_url, _body, _progress, signal) =>
      new Promise((_resolve, reject) => {
        cancel.abort();
        signal.addEventListener("abort", () => reject(new UploadCancelled()));
      });
    await expect(
      uploadMedia(file(8 * MB), { name: "Promo", putPart: put, signal: cancel.signal }),
    ).rejects.toBeInstanceOf(UploadCancelled);
    await expect.poll(() => calls.aborted).toBe(1);
  });

  it("says when the library is full", async () => {
    server.use(
      api("post", "/v1/media/uploads", () =>
        problem(413, "quota_exceeded", "This upload would pass your plan's storage."),
      ),
    );
    await expect(uploadMedia(file(10), { name: "x" })).rejects.toMatchObject({
      code: "quota_exceeded",
    });
  });

  it("guesses a type the browser left out", async () => {
    const calls = fakeServer(10, MB, 1);
    await uploadMedia(file(10, "clip.MOV", ""), { name: "x", putPart: async () => '"e"' });
    expect(calls.created).toMatchObject({ content_type: "video/quicktime" });
  });
});
