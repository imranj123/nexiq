import { describe, expect, it } from "vitest";
import { me } from "@/test/server";
import { atLeast, can, isPlatformAdmin } from "./permissions";

describe("permissions", () => {
  it("ranks the org roles like the server", () => {
    expect(atLeast("owner", "admin")).toBe(true);
    expect(atLeast("admin", "admin")).toBe(true);
    expect(atLeast("publisher", "admin")).toBe(false);
    expect(atLeast("editor", "publisher")).toBe(false);
    expect(atLeast("viewer", "viewer")).toBe(true);
    expect(atLeast(undefined, "viewer")).toBe(false);
    expect(atLeast("platform_admin", "viewer")).toBe(false);
  });

  it("only lets org members act in an org", () => {
    expect(can(me.owner, "owner")).toBe(true);
    expect(can(me.viewer, "editor")).toBe(false);
    expect(can(me.viewer, "viewer")).toBe(true);
    // Staff reach a tenant only through a support session, which is org-scoped.
    expect(can(me.staff, "viewer")).toBe(false);
    expect(can(null, "viewer")).toBe(false);
  });

  it("knows a platform admin", () => {
    expect(isPlatformAdmin(me.staff)).toBe(true);
    expect(isPlatformAdmin({ ...me.staff, platform_role: "platform_support" })).toBe(false);
    expect(isPlatformAdmin(me.owner)).toBe(false);
  });
});
