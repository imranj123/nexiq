import { describe, expect, it } from "@jest/globals";

import type { Sideload } from "@/lib/api";
import { carryBundle, SideloadCancelled, type SideloadIO } from "../sideload";

const CHUNK = 4;

/** A screen's setup API in memory: chunks in order, like nexiqd's. */
function screen(size: number, drop: (call: number, n: number) => "before" | "after" | null) {
  let received = 0;
  let calls = 0;
  const installed: string[] = [];
  const state = (): Sideload => ({
    id: "up1",
    sha256: "a".repeat(64),
    size,
    version: "2026.10.0",
    chunk_size: CHUNK,
    received_bytes: received,
    next_chunk: Math.floor(received / CHUNK),
  });
  const io: SideloadIO = {
    download: async () => "file:///bundle",
    readPart: async (_uri, start, length) => new ArrayBuffer(Math.min(length, size - start)),
    start: async () => state(),
    get: async () => state(),
    put: async (_t, _id, n, body) => {
      calls++;
      const what = drop(calls, n);
      if (what === "before") throw new Error("The player didn't answer.");
      if (n * CHUNK !== received) throw new Error("out of order");
      received += body.byteLength;
      if (what === "after") throw new Error("The player didn't answer."); // stored, answer lost
      return state();
    },
    install: async (_t, id) => {
      installed.push(id);
      return { phase: "verifying", version: "2026.10.0" };
    },
  };
  return { io, installed, received: () => received };
}

const bundle = { sha256: "a".repeat(64), size: 10, version: "2026.10.0" };

describe("carryBundle", () => {
  it("sends every chunk and installs", async () => {
    const s = screen(10, () => null);
    const seen: number[] = [];
    const st = await carryBundle("tok", "file:///b", bundle, { io: s.io, onProgress: (n) => seen.push(n) });
    expect(st.phase).toBe("verifying");
    expect(s.received()).toBe(10);
    expect(s.installed).toEqual(["up1"]);
    expect(seen.at(-1)).toBe(10);
  });

  it("resumes after the network drops, even when a chunk's answer was lost", async () => {
    const s = screen(10, (call) => (call === 2 ? "before" : call === 3 ? "after" : null));
    await carryBundle("tok", "file:///b", bundle, { io: s.io, backoff: () => 0 });
    expect(s.received()).toBe(10);
    expect(s.installed).toEqual(["up1"]);
  });

  it("gives up after too many failures in a row", async () => {
    const s = screen(10, () => "before");
    await expect(carryBundle("tok", "file:///b", bundle, { io: s.io, tries: 3, backoff: () => 0 })).rejects.toThrow(
      "didn't answer",
    );
    expect(s.installed).toEqual([]);
  });

  it("stops when cancelled", async () => {
    const s = screen(10, () => null);
    const ctl = new AbortController();
    ctl.abort();
    await expect(carryBundle("tok", "file:///b", bundle, { io: s.io, signal: ctl.signal })).rejects.toBeInstanceOf(
      SideloadCancelled,
    );
  });
});
