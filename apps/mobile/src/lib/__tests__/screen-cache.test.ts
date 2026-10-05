import { beforeEach, describe, expect, it, jest } from "@jest/globals";

import type { CacheStore } from "../screen-cache";

// Screens open on what they last showed and refresh behind it. The cache
// belongs to one organization: another one, or signing out, starts empty.

let mockOrg: string | undefined = "org_1";
jest.mock("expo-file-system", () => ({ File: class {}, Paths: {} }));
jest.mock("@/lib/api", () => ({ getSession: () => (mockOrg ? { org: { id: mockOrg } } : null) }));

// eslint-disable-next-line @typescript-eslint/no-require-imports -- loads after the mocks above
const cache = require("../screen-cache") as typeof import("../screen-cache");

function memory(): CacheStore & { text?: string } {
  const store: CacheStore & { text?: string } = {
    read: () => store.text,
    write: (text) => {
      store.text = text;
    },
    remove: () => {
      store.text = undefined;
    },
  };
  return store;
}

beforeEach(() => {
  mockOrg = "org_1";
  jest.useFakeTimers();
});

describe("screen cache", () => {
  it("remembers what a screen showed, and saves it for the next launch", () => {
    const store = memory();
    cache.setCacheStoreForTests(store);
    expect(cache.isCached("fleet:devices")).toBe(false);
    cache.remember("fleet:devices", [{ id: "dev_1" }]);
    expect(cache.cached("fleet:devices")).toEqual([{ id: "dev_1" }]);
    jest.runAllTimers();

    cache.setCacheStoreForTests(store); // a cold start
    expect(cache.cached("fleet:devices")).toEqual([{ id: "dev_1" }]);
  });

  it("keeps one organization's screens from another's", () => {
    const store = memory();
    cache.setCacheStoreForTests(store);
    cache.remember("fleet:devices", [{ id: "dev_1" }]);
    jest.runAllTimers();
    mockOrg = "org_2";
    expect(cache.isCached("fleet:devices")).toBe(false);
  });

  it("forgets everything on signing out, and caches nothing without a session", () => {
    const store = memory();
    cache.setCacheStoreForTests(store);
    cache.remember("menus", ["m"]);
    jest.runAllTimers();
    cache.clearScreenCache();
    expect(store.text).toBeUndefined();
    expect(cache.isCached("menus")).toBe(false);
    mockOrg = undefined;
    cache.remember("menus", ["m"]);
    expect(cache.isCached("menus")).toBe(false);
  });

  it("reads a damaged file as empty", () => {
    const store = memory();
    store.text = "{nope";
    cache.setCacheStoreForTests(store);
    expect(cache.isCached("fleet:devices")).toBe(false);
  });
});
