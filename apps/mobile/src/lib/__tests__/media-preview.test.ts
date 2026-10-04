import { describe, expect, it, jest } from "@jest/globals";

// The library polls, and the cloud signs every media URL afresh on each read:
// an image keeps the URL it has while it names the same file and has time to
// run, so it doesn't blank and load again every few seconds.

jest.mock("expo-file-system", () => ({ Directory: class {}, File: class {}, Paths: {} }));

// eslint-disable-next-line @typescript-eslint/no-require-imports -- loads after the mock above
const { steadyPreview } = require("../media-preview") as typeof import("../media-preview");

const signed = (path: string, date: string, expires = 3600, sig = "a") =>
  `https://media.nexiqcloud.com/bucket/${path}?X-Amz-Date=${date}&X-Amz-Expires=${expires}&X-Amz-Signature=${sig}`;
const at = (iso: string) => Date.parse(iso);

describe("steadyPreview", () => {
  it("keeps the URL on screen when a reload signs the same file again", () => {
    const shown = signed("thumbs/x.jpg", "20261004T120000Z", 3600, "a");
    const next = signed("thumbs/x.jpg", "20261004T120004Z", 3600, "b");
    expect(steadyPreview(shown, next, at("2026-10-04T12:00:04Z"))).toBe(shown);
  });

  it("takes the new URL for a different file", () => {
    const shown = signed("thumbs/x.jpg", "20261004T120000Z");
    const next = signed("thumbs/y.jpg", "20261004T120004Z");
    expect(steadyPreview(shown, next, at("2026-10-04T12:00:04Z"))).toBe(next);
  });

  it("takes the new URL when the one on screen is about to expire", () => {
    const shown = signed("thumbs/x.jpg", "20261004T120000Z", 3600, "a");
    const next = signed("thumbs/x.jpg", "20261004T125700Z", 3600, "b");
    expect(steadyPreview(shown, next, at("2026-10-04T12:57:00Z"))).toBe(next);
  });

  it("passes through what it can't judge: nothing shown, nothing new, no expiry", () => {
    const next = signed("thumbs/x.jpg", "20261004T120000Z");
    expect(steadyPreview(undefined, next)).toBe(next);
    expect(steadyPreview(next, undefined)).toBeUndefined();
    expect(steadyPreview("file:///cache/a.jpg", "file:///cache/b.jpg")).toBe("file:///cache/b.jpg");
    expect(steadyPreview("https://x.test/a.jpg", "https://x.test/a.jpg?v=2")).toBe("https://x.test/a.jpg?v=2");
  });
});
