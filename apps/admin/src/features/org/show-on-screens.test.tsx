import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { routes } from "@/entries/org/routes";
import { renderPage } from "@/test/render";
import { api, me, problem, server } from "@/test/server";

const device = {
  id: "dev_a",
  name: "Lobby",
  model: "raspberry-pi-3",
  status: "active" as const,
  online: true,
  last_seen: null,
  workspace_id: null,
  playlist_id: null,
  layout_id: "lay_old" as string | null,
  group_id: null,
  tags: [],
  capabilities: [],
  telemetry: {},
  created_at: "2026-09-26T10:00:00Z",
  board: "rpi3_64",
  versions: {},
  manifest_version: 3,
  applied_manifest_version: 3,
};
const devices = [
  device,
  { ...device, id: "dev_b", name: "Bar" },
  { ...device, id: "dev_c", name: "Window", layout_id: "lay_1" },
];

const layout = {
  id: "lay_1",
  name: "Split copy",
  template: "fullscreen" as const,
  is_template: false,
  zones: [],
  status: "published" as const,
  has_unpublished_changes: false,
  version: 2,
  created_at: "2026-09-26T10:00:00Z",
  updated_at: "2026-09-26T10:00:00Z",
};
const playlist = {
  id: "pl_1",
  name: "Specials",
  items: [],
  status: "published" as const,
  has_unpublished_changes: false,
  version: 3,
  created_at: "2026-09-26T10:00:00Z",
  updated_at: "2026-09-26T10:00:00Z",
};

describe("show on screens", () => {
  let sent: Record<string, unknown>;
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
    sent = {};
    server.use(
      api("get", "/v1/devices", { items: devices }),
      api("get", "/v1/layouts/{id}", layout),
      api("get", "/v1/playlists/{id}", playlist),
      api("patch", "/v1/devices/{id}", async (req, params) => {
        sent[params.id ?? ""] = await req.json();
        return device;
      }),
    );
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  const openDialog = async (user: ReturnType<typeof userEvent.setup>) => {
    await user.click(
      await screen.findByRole("button", { name: "Show on screens" }, { timeout: 5000 }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Show on screens" });
    await within(dialog).findByRole("checkbox", { name: /Lobby/ });
    return dialog;
  };

  it("sets a layout on the chosen screens only", async () => {
    const user = userEvent.setup();
    renderPage(routes, "/layouts/lay_1");
    const dialog = await openDialog(user);
    // The screen already showing it is ticked, and there is nothing to change.
    const already = within(dialog).getByRole("checkbox", { name: /Window/ });
    expect(already).toBeChecked();
    expect(already).toBeDisabled();
    expect(within(dialog).getByRole("button", { name: "Show" })).toBeDisabled();

    await user.click(within(dialog).getByRole("checkbox", { name: /Lobby/ }));
    await user.click(within(dialog).getByRole("button", { name: "Show" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(sent).toEqual({ dev_a: { layout_id: "lay_1" } });
  }, 20_000);

  it("takes the layout off when a playlist is to show", async () => {
    const user = userEvent.setup();
    renderPage(routes, "/playlists/pl_1");
    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("checkbox", { name: /Lobby/ }));
    await user.click(within(dialog).getByRole("button", { name: "Show" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(sent).toEqual({ dev_a: { playlist_id: "pl_1", layout_id: null } });
  }, 20_000);

  it("names the screen that was refused, and still sets the others", async () => {
    server.use(
      api("patch", "/v1/devices/{id}", async (req, params) => {
        if (params.id === "dev_b") return problem(403, "forbidden", "Not your workspace.");
        sent[params.id ?? ""] = await req.json();
        return device;
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/layouts/lay_1");
    const dialog = await openDialog(user);
    await user.click(within(dialog).getByRole("checkbox", { name: /Lobby/ }));
    await user.click(within(dialog).getByRole("checkbox", { name: /Bar/ }));
    await user.click(within(dialog).getByRole("button", { name: "Show" }));
    expect(await screen.findByText(/Bar: Not your workspace\./)).toBeInTheDocument();
    expect(screen.getByRole("dialog", { name: "Show on screens" })).toBeInTheDocument();
    expect(sent).toEqual({ dev_a: { layout_id: "lay_1" } });
  }, 20_000);

  it("waits for changes to be published", async () => {
    server.use(api("get", "/v1/layouts/{id}", { ...layout, has_unpublished_changes: true }));
    renderPage(routes, "/layouts/lay_1");
    expect(
      await screen.findByRole("button", { name: "Show on screens" }, { timeout: 5000 }),
    ).toBeDisabled();
  }, 20_000);

  it("is for publishers", async () => {
    server.use(api("get", "/v1/me", { ...me.owner, role: "editor" as const }));
    renderPage(routes, "/layouts/lay_1");
    await screen.findByRole("button", { name: /Ask to publish|Publish/ }, { timeout: 5000 });
    expect(screen.queryByRole("button", { name: "Show on screens" })).not.toBeInTheDocument();
  }, 20_000);
});
