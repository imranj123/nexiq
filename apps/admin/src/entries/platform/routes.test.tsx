import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderPage } from "@/test/render";
import { api, billingView, me, server, standardPlan } from "@/test/server";
import { routes } from "./routes";

const acme = {
  id: "org_acme",
  name: "Acme",
  slug: "acme",
  plan: "enterprise",
  status: "active" as const,
  mfa_required: false,
  created_at: "2026-09-01T10:00:00Z",
  usage: { members: 3, devices: 2, online_devices: 1, workspaces: 1 },
  features: [],
  features_in_effect: [],
  billing_status: "active" as const,
  dunning: "good" as const,
  mrr_cents: 90000,
};

const pages: [path: string, heading: string][] = [
  ["/releases", "Releases"],
  ["/rollouts", "Rollouts"],
  ["/", "Overview"],
  ["/orgs", "Organizations"],
  ["/inventory", "Inventory"],
  ["/support", "Support sessions"],
  ["/staff", "Staff"],
  ["/audit", "Audit"],
  ["/account", "Security"],
];

describe("platform console", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "platform", app_url: "", admin_url: "" };
    server.use(api("get", "/v1/me", me.staff));
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it.each(pages)("renders %s", async (path, heading) => {
    renderPage(routes, path);
    expect(
      await screen.findByRole("heading", { level: 1, name: heading }, { timeout: 3000 }),
    ).toBeInTheDocument();
  });

  it("freezes every OS update with a reason, and shows it until lifted", async () => {
    let frozen = false;
    let reason = "";
    server.use(
      api("get", "/v1/platform/ota-freeze", () =>
        frozen
          ? {
              frozen: true,
              reason,
              frozen_by: "usr_boss",
              frozen_at: "2026-10-23T08:00:00Z",
            }
          : { frozen: false },
      ),
      api("put", "/v1/platform/ota-freeze", async (req) => {
        reason = ((await req.json()) as { reason: string }).reason;
        frozen = true;
        return { frozen: true, reason, frozen_by: "usr_boss", frozen_at: "2026-10-23T08:00:00Z" };
      }),
      api("delete", "/v1/platform/ota-freeze", () => {
        frozen = false;
        return new Response(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/rollouts");
    await user.click(await screen.findByRole("button", { name: /freeze all updates/i }));
    const freeze = screen.getByRole("button", { name: /^freeze$/i });
    expect(freeze).toBeDisabled();
    await user.type(screen.getByLabelText("Why"), "2026.10.0 fails on Pi 4");
    await user.click(freeze);
    expect(await screen.findByText("OS updates are frozen fleet-wide")).toBeInTheDocument();
    expect(screen.getByText(/2026\.10\.0 fails on Pi 4/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /lift the freeze/i }));
    await user.click(screen.getByRole("button", { name: /^lift$/i }));
    expect(await screen.findByRole("button", { name: /freeze all updates/i })).toBeInTheDocument();
  });

  it("shows the fleet numbers on the overview", async () => {
    renderPage(routes, "/");
    // 7 accounts; 1 of 2 screens online.
    expect(await screen.findByText("7")).toBeInTheDocument();
    expect(screen.getByText("50%")).toBeInTheDocument();
  });

  it("lists organizations and opens one", async () => {
    server.use(
      api("get", "/v1/platform/orgs", { items: [acme] }),
      api("get", "/v1/platform/orgs/{id}", acme),
      api("get", "/v1/platform/orgs/{id}/members", []),
      api("get", "/v1/platform/orgs/{id}/workspaces", []),
    );
    const user = userEvent.setup();
    const { router } = renderPage(routes, "/orgs");
    await user.click(await screen.findByText("Acme", {}, { timeout: 3000 }));
    expect(
      await screen.findByRole("heading", { level: 1, name: /Acme/ }, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/orgs/org_acme");
  });

  it("turns a Labs feature on for one organization", async () => {
    const sent: unknown[] = [];
    server.use(
      api("get", "/v1/platform/orgs/{id}", acme),
      api("get", "/v1/platform/orgs/{id}/members", []),
      api("get", "/v1/platform/orgs/{id}/workspaces", []),
      api("patch", "/v1/platform/orgs/{id}", async (req) => {
        sent.push(await req.json());
        return { ...acme, features: ["walls"], features_in_effect: ["walls"] };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/orgs/org_acme");
    const walls = await screen.findByRole("switch", { name: "Video walls" }, { timeout: 3000 });
    expect(walls).not.toBeChecked();
    await user.click(walls);
    await waitFor(() => expect(sent).toEqual([{ features: ["walls"] }]));
  });

  it("does not open for an org member", async () => {
    server.use(api("get", "/v1/me", me.owner));
    renderPage(routes, "/orgs");
    expect(await screen.findByText("You can't open this")).toBeInTheDocument();
  });
});

describe("plans and billing", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "platform", app_url: "", admin_url: "" };
    server.use(api("get", "/v1/me", me.staff));
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("lists plans and creates a contract plan", async () => {
    let sent: Record<string, unknown> = {};
    server.use(
      api("post", "/v1/platform/plans", async (req) => {
        sent = (await req.json()) as Record<string, unknown>;
        return { ...(sent as object), currency: "usd", archived: false } as never;
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/plans");
    expect(await screen.findByText("Standard", {}, { timeout: 3000 })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "New plan" }));
    await user.type(screen.getByLabelText("Key"), "acme-2027");
    await user.type(screen.getByLabelText("Name"), "Acme contract");
    await user.type(screen.getByLabelText("Screens"), "400");
    await user.click(screen.getByRole("button", { name: "Create" }));
    await vi.waitFor(() =>
      expect(sent).toMatchObject({
        id: "acme-2027",
        name: "Acme contract",
        billing: "manual",
        device_limit: 400,
      }),
    );
  });

  it("moves a payments.lk plan's subscribers and sets where the app may buy", async () => {
    const lk = {
      ...standardPlan,
      id: "lk-standard",
      billing: "paymentslk" as const,
      pricing: "flat" as const,
      currency: "lkr",
      unit_amount_cents: 450000,
      provider_price_id: "price_lk2",
      organizations: 4,
    };
    let moved = false;
    let settings: unknown;
    let patched: Record<string, unknown> = {};
    server.use(
      api("get", "/v1/platform/plans", [lk]),
      api("patch", "/v1/platform/plans/{id}", async (req) => {
        patched = (await req.json()) as Record<string, unknown>;
        return lk;
      }),
      api("post", "/v1/platform/plans/{id}/move-subscribers", () => {
        moved = true;
        return { moved: 4, failed: [] };
      }),
      api("patch", "/v1/platform/billing-settings", async (req) => {
        settings = await req.json();
        return { trial_screens: 1, mobile_checkout: { android: true, ios: true } };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/plans");
    await user.click(await screen.findByText("Standard", {}, { timeout: 3000 }));
    expect(screen.getByDisplayValue("price_lk2")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Move subscribers to the current price" }));
    expect(await screen.findByText("4 moved")).toBeInTheDocument();
    expect(moved).toBe(true);
    await user.click(screen.getByRole("button", { name: "Save" }));
    await vi.waitFor(() => expect(patched.name).toBe("Standard"));
    expect(patched).not.toHaveProperty("provider_price_id");

    await user.click(await screen.findByRole("switch", { name: "iOS app can subscribe" }));
    await vi.waitFor(() =>
      expect(settings).toEqual({ mobile_checkout: { android: true, ios: true } }),
    );
  });

  it("shows revenue on the overview", async () => {
    renderPage(routes, "/");
    expect(await screen.findByText("$120")).toBeInTheDocument();
    expect(screen.getByText("$1,440 a year")).toBeInTheDocument();
  });

  it("manages an organization's billing", async () => {
    let sent: unknown;
    server.use(
      api("get", "/v1/platform/orgs/{id}", acme),
      api("get", "/v1/platform/orgs/{id}/members", []),
      api("get", "/v1/platform/orgs/{id}/workspaces", []),
      api("get", "/v1/platform/orgs/{id}/billing", billingView),
      api("patch", "/v1/platform/orgs/{id}/billing", async (req) => {
        sent = await req.json();
        return billingView;
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/orgs/org_acme");
    await user.click(await screen.findByRole("tab", { name: "Billing" }, { timeout: 3000 }));
    const seats = await screen.findByLabelText("Seats");
    await user.clear(seats);
    await user.type(seats, "25");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await vi.waitFor(() => expect(sent).toEqual({ seat_limit: 25 }));
  });
});
