import { describe, expect, it, jest } from "@jest/globals";

import type { SourceStore } from "../upload-sources";

// A failed item is sent again from the file it came from, even after the app
// was closed: the phone remembers each upload's file until the item is ready.

jest.mock("expo-file-system", () => ({ File: class {}, Paths: {} }));

type Sources = typeof import("../upload-sources");
// eslint-disable-next-line @typescript-eslint/no-require-imports -- loads after the mock above
const { forgetSource, pruneSources, rememberSource, sourceFor } = require("../upload-sources") as Sources;

function memory(files: string[] = []): SourceStore & { text?: string } {
  const store: SourceStore & { text?: string } = {
    read: () => store.text,
    write: (text) => {
      store.text = text;
    },
    exists: (uri) => files.includes(uri),
  };
  return store;
}

const photo = { uri: "file:///cache/ImagePicker/a.jpg", name: "Menu", contentType: "image/jpeg", size: 10 };

describe("upload sources", () => {
  it("remembers an upload's file while it is still on the phone", () => {
    const store = memory([photo.uri]);
    rememberSource("med_1", photo, store);
    expect(sourceFor("med_1", store)).toEqual(photo);
    expect(sourceFor("med_2", store)).toBeUndefined();
  });

  it("offers nothing once the picker's copy is gone", () => {
    const store = memory([]);
    rememberSource("med_1", photo, store);
    expect(sourceFor("med_1", store)).toBeUndefined();
  });

  it("keeps sources of items not ready yet, and forgets the rest", () => {
    const store = memory([photo.uri]);
    rememberSource("med_ready", photo, store);
    rememberSource("med_failed", photo, store);
    rememberSource("med_gone", photo, store);
    pruneSources(
      [
        { id: "med_ready", status: "ready" },
        { id: "med_failed", status: "failed" },
      ],
      store,
    );
    expect(sourceFor("med_failed", store)).toEqual(photo);
    expect(sourceFor("med_ready", store)).toBeUndefined();
    expect(sourceFor("med_gone", store)).toBeUndefined();
    forgetSource("med_failed", store);
    expect(sourceFor("med_failed", store)).toBeUndefined();
  });

  it("reads a damaged store as empty", () => {
    const store = memory([photo.uri]);
    store.text = "{not json";
    expect(sourceFor("med_1", store)).toBeUndefined();
    rememberSource("med_1", photo, store);
    expect(sourceFor("med_1", store)).toEqual(photo);
  });
});
