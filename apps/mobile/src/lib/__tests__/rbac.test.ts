import { describe, expect, it } from "@jest/globals";
import { atLeast } from "@/lib/playlist";
import { ApiError, isConflict } from "@/lib/api";

describe("atLeast", () => {
  it("orders roles", () => {
    expect(atLeast("owner", "publisher")).toBe(true);
    expect(atLeast("publisher", "publisher")).toBe(true);
    expect(atLeast("editor", "publisher")).toBe(false);
    expect(atLeast(undefined, "viewer")).toBe(false);
  });
});

describe("ApiError helpers", () => {
  it("detects version conflicts", () => {
    expect(isConflict(new ApiError(409, { status: 409, title: "Conflict", code: "version_conflict" }))).toBe(true);
    expect(isConflict(new ApiError(403, { status: 403, title: "Forbidden" }))).toBe(false);
  });
});
