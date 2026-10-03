import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { routes } from "@/entries/org/routes";
import { safeNext, withNext } from "@/lib/next";
import { renderPage } from "@/test/render";
import { api, server } from "@/test/server";

const device = {
  id: "k5xq2m7a4bz3cdefgh2j",
  name: "Lobby",
  model: "raspberry-pi-4",
  status: "active" as const,
  online: true,
  last_seen: null,
  workspace_id: null,
  playlist_id: null,
  layout_id: null,
  group_id: null,
  tags: [],
  capabilities: [],
  telemetry: {
    status: { net: { ssid: "Venue", ip: "10.0.0.7" }, storage: { free_mb: 2048, total_mb: 8000 } },
    metrics: { uptime_s: 7200, cpu_pct: 12.4, temp_c: 51.2 },
  },
  created_at: "2026-09-26T10:00:00Z",
  board: "rpi4_64",
  versions: { os: "1.4.0", daemon: "1.2.3", proto: 1 },
  manifest_version: 3,
  applied_manifest_version: 3,
  manifest_status: "applied" as const,
  clone_suspected_at: "2026-09-26T11:00:00Z",
};

describe("screens", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("claims a screen from its claim link, with no code to type", async () => {
    let sent: unknown;
    server.use(
      api("post", "/v1/devices/claim", async (req) => {
        sent = await req.json();
        return device;
      }),
      api("get", "/v1/devices/{id}", device),
    );
    const user = userEvent.setup();
    const token = "tok_0123456789abcdef";
    // QR links hit /claim?c=… then land here; exercise the dialog state directly.
    const { router } = renderPage(routes, `/?claim=1&c=${encodeURIComponent(token)}`);
    expect(
      await screen.findByRole("dialog", { name: "Add a screen" }, { timeout: 10_000 }),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(/You scanned the code on a screen/, {}, { timeout: 10_000 }),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Pairing code")).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("Name (optional)"), "Lobby");
    await user.click(screen.getByRole("button", { name: "Add screen" }));
    // The claim, a navigation and the screen's own load: more than findBy's
    // default second on a busy machine.
    await screen.findByRole("heading", { level: 1, name: /Lobby/ }, { timeout: 5000 });
    expect(sent).toEqual({ claim_token: token, name: "Lobby" });
    expect(router.state.location.pathname).toBe(`/screens/${device.id}`);
  }, 20_000);

  it("redirects a screen QR claim link to the add-screen dialog", async () => {
    const token = "tok_qr_redirect";
    const { router } = renderPage(routes, `/claim?c=${token}`);
    await waitFor(
      () => {
        expect(router.state.location.pathname).toBe("/");
        expect(router.state.location.search).toContain("claim=1");
        expect(router.state.location.search).toContain(token);
      },
      { timeout: 10_000 },
    );
  }, 15_000);

  it("shows what a screen reports, a clone suspicion, and its commands", async () => {
    let cleared = false;
    server.use(
      api("get", "/v1/devices/{id}", () =>
        cleared ? { ...device, clone_suspected_at: undefined } : device,
      ),
      api("get", "/v1/devices/{id}/commands", {
        items: [
          {
            id: "cmd_1",
            device_id: device.id,
            name: "reboot",
            status: "succeeded",
            created_at: "2026-09-26T11:30:00Z",
            expires_at: "2026-09-26T11:35:00Z",
          },
          {
            id: "cmd_2",
            device_id: device.id,
            name: "screenshot",
            status: "unsupported",
            created_at: "2026-09-26T11:31:00Z",
            expires_at: "2026-09-26T11:36:00Z",
          },
        ],
      }),
      api("delete", "/v1/devices/{id}/clone-suspicion", () => {
        cleared = true;
        return { ...device, clone_suspected_at: undefined };
      }),
      api("get", "/v1/devices/{id}/update", {
        can_update: true,
        version: "2026.9.0",
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, `/screens/${device.id}`);
    expect(await screen.findByText("Possible clone")).toBeInTheDocument();
    expect(screen.getByText("Venue")).toBeInTheDocument();
    expect(screen.getByText("10.0.0.7")).toBeInTheDocument();
    expect(screen.getByText("OS 1.4.0 · nexiqd 1.2.3")).toBeInTheDocument();
    expect(await screen.findByText(/Up to date\./, {}, { timeout: 10_000 })).toBeInTheDocument();
    const history = await screen.findByRole(
      "list",
      { name: "Command history" },
      { timeout: 10_000 },
    );
    expect(within(history).getByText("Reboot")).toBeInTheDocument();
    expect(within(history).getByText("Not supported")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Mark as checked" }));
    await screen.findByText("Marked as checked");
    expect(cleared).toBe(true);
  }, 20_000);
});

describe("a screen's software", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("offers a newer release and sends it on Update now", async () => {
    let asked = false;
    const available = {
      id: "rel_1",
      version: "2026.10.0",
      compatible: "nexiq-signage-rpi4_64",
      channel: "stable" as const,
      status: "ready" as const,
      size: 1000,
      notes: "",
      created_at: "2026-09-27T10:00:00Z",
    };
    server.use(
      api("get", "/v1/devices/{id}", device),
      api("get", "/v1/devices/{id}/update", {
        version: "2026.9.0",
        slot: "A",
        can_update: true,
        available,
      }),
      api("post", "/v1/devices/{id}/update", () => {
        asked = true;
        return {
          offer_id: "ota_1",
          version: "2026.10.0",
          phase: "offered",
          offered_at: "2026-09-27T10:00:00Z",
          updated_at: "2026-09-27T10:00:00Z",
        };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, `/screens/${device.id}`);
    expect(await screen.findByText("2026.10.0")).toBeInTheDocument();
    expect(screen.getByText("Runs 2026.9.0 (slot A).")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Update now" }));
    await screen.findByText("Update sent to the screen");
    expect(asked).toBe(true);
  });
});

describe("where a hand-off lands", () => {
  it("only ever goes to a path on this host", () => {
    expect(safeNext("/claim?c=abc")).toBe("/claim?c=abc");
    for (const bad of [null, "", "https://evil.test/", "//evil.test", "/\\evil.test", "claim"]) {
      expect(safeNext(bad)).toBe("/");
    }
  });

  it("carries the claim link through the hand-off link only", () => {
    expect(withNext("http://acme.nexiq.localhost/auth/handoff?code=x", "/claim?c=t")).toBe(
      "http://acme.nexiq.localhost/auth/handoff?code=x&next=%2Fclaim%3Fc%3Dt",
    );
    expect(withNext("http://acme.nexiq.localhost/login", "/claim?c=t")).toBe(
      "http://acme.nexiq.localhost/login",
    );
  });
});
