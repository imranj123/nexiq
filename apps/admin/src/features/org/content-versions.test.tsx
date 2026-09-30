import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { routes } from "@/entries/org/routes";
import { renderPage } from "@/test/render";
import { api, me, problem, server } from "@/test/server";

// Content carries a version: changes send it back as If-Match, a refusal
// because someone else changed it first opens the conflict dialog, and
// playlists and layouts show what screens have yet to get.

const playlist = {
  id: "pl_1",
  name: "Lobby loop",
  status: "published" as const,
  has_unpublished_changes: true,
  version: 3,
  items: [{ id: "it_1", kind: "layout" as const, duration_sec: 8, layout: { title: "Hello" } }],
  created_at: "2026-09-01T00:00:00Z",
  updated_at: "2026-09-02T00:00:00Z",
};

const widget = {
  id: "wdg_1",
  name: "Clock",
  type: "clock" as const,
  config: {},
  version: 7,
};

describe("content versions", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("shows unpublished changes and saves against the loaded version", async () => {
    const ifMatch: (string | null)[] = [];
    server.use(
      api("get", "/v1/playlists/{id}", playlist),
      api("patch", "/v1/playlists/{id}", async (req) => {
        ifMatch.push(req.headers.get("If-Match"));
        return { ...playlist, name: "Lobby", version: playlist.version + ifMatch.length };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/playlists/pl_1");
    expect(await screen.findByText("Unpublished changes", {}, { timeout: 3000 })).toBeVisible();

    const name = screen.getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Lobby");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(ifMatch).toEqual(['"3"']));

    // The next save builds on the version the first one made.
    await user.type(name, "!");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(ifMatch).toEqual(['"3"', '"4"']));
  });

  it("asks to reload when someone else changed it first", async () => {
    let reads = 0;
    server.use(
      api("get", "/v1/playlists/{id}", () => {
        reads++;
        return reads === 1 ? playlist : { ...playlist, name: "Their name", version: 9 };
      }),
      api("patch", "/v1/playlists/{id}", () =>
        problem(412, "version_conflict", "Someone else changed it since you loaded it."),
      ),
    );
    const user = userEvent.setup();
    renderPage(routes, "/playlists/pl_1");
    const name = await screen.findByLabelText("Name", {}, { timeout: 3000 });
    await user.type(name, " mine");
    await user.click(screen.getByRole("button", { name: "Save" }));

    const dialog = await screen.findByRole("alertdialog", { name: "Changed by someone else" });
    await user.click(within(dialog).getByRole("button", { name: "Reload" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    // The editor starts again from their version.
    expect(await screen.findByDisplayValue("Their name")).toBeInTheDocument();
  });

  it("publishes for a publisher, and asks for approval for an editor", async () => {
    const published: (string | null)[] = [];
    server.use(
      api("get", "/v1/playlists/{id}", playlist),
      api("post", "/v1/playlists/{id}/publish", (req) => {
        published.push(req.headers.get("If-Match"));
        return { ...playlist, has_unpublished_changes: false };
      }),
    );
    const user = userEvent.setup();
    const { unmount } = renderPage(routes, "/playlists/pl_1");
    await user.click(await screen.findByRole("button", { name: /Publish/ }, { timeout: 3000 }));
    await waitFor(() => expect(published).toEqual(['"3"']));
    unmount();

    server.use(api("get", "/v1/me", { ...me.owner, role: "editor" as const }));
    renderPage(routes, "/playlists/pl_1");
    expect(
      await screen.findByRole("button", { name: /Ask to publish/ }, { timeout: 3000 }),
    ).toBeEnabled();
    expect(screen.queryByRole("button", { name: /^Publish$/ })).not.toBeInTheDocument();
  });

  it("explains in the dialog why something in use can't be deleted", async () => {
    let ifMatch: string | null = null;
    server.use(
      api("get", "/v1/widgets", { items: [widget] }),
      api("delete", "/v1/widgets/{id}", (req) => {
        ifMatch = req.headers.get("If-Match");
        return problem(409, "in_use", "A layout shows it; take it out of the layout first.");
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/widgets");
    await user.click(
      await screen.findByRole("button", { name: "Actions for Clock" }, { timeout: 3000 }),
    );
    await user.click(await screen.findByRole("menuitem", { name: /Delete/ }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));
    expect(
      await within(dialog).findByText("A layout shows it; take it out of the layout first."),
    ).toBeVisible();
    expect(ifMatch).toBe('"7"');
  });
});

describe("labs features", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("are hidden until turned on", async () => {
    renderPage(routes, "/walls");
    expect(await screen.findByText("Not turned on", {}, { timeout: 3000 })).toBeVisible();
    const nav = screen.getByRole("navigation", { name: /main|primary|sidebar/i });
    expect(within(nav).queryByRole("link", { name: "Video walls" })).not.toBeInTheDocument();
  });

  it("appear once turned on", async () => {
    server.use(api("get", "/v1/me", { ...me.owner, features: ["walls"] }));
    renderPage(routes, "/walls");
    const nav = await screen.findByRole("navigation", { name: /main|primary|sidebar/i });
    expect(
      await within(nav).findByRole("link", { name: "Video walls" }, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Mesh" })).not.toBeInTheDocument();
    expect(await screen.findByText("No video walls")).toBeVisible();
  });
});
