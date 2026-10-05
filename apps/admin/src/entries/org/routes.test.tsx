import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderPage } from "@/test/render";
import { api, billingView, me, problem, server, standardPlan } from "@/test/server";
import { routes } from "./routes";

const pages: [path: string, heading: string][] = [
  ["/", "Screens"],
  ["/schedule", "Schedule"],
  ["/content", "Content"],
  ["/menu", "Menu"],
  ["/playlists", "Playlists"],
  ["/layouts", "Layouts"],
  ["/widgets", "Widgets"],
  ["/approvals", "Approvals"],
  ["/reports", "Reports"],
  ["/activity", "Activity"],
  ["/walls", "Video walls"],
  ["/mesh", "Mesh"],
  ["/team", "Team"],
  ["/settings", "Settings"],
  ["/security", "Security"],
  ["/billing", "Billing"],
];

describe("org console", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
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

  it("sends a visitor without a session to sign in", async () => {
    server.use(api("get", "/v1/me", () => problem(401, "unauthenticated", "Sign in first.")));
    const { router } = renderPage(routes, "/playlists");
    expect(await screen.findByRole("button", { name: "Sign in" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/login");
  });

  it("does not open for platform staff", async () => {
    server.use(api("get", "/v1/me", me.staff));
    const { router } = renderPage(routes, "/");
    expect(await screen.findByText("You can't open this")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/");
  });

  it("shows an unknown page as not found", async () => {
    renderPage(routes, "/nope");
    expect(await screen.findByText(/not found/i)).toBeInTheDocument();
  });

  it("shows a missing screen as not found", async () => {
    server.use(api("get", "/v1/devices/{id}", () => problem(404, "not_found", "No such device.")));
    renderPage(routes, "/screens/dev_gone");
    expect(await screen.findByText(/not found/i, {}, { timeout: 3000 })).toBeInTheDocument();
  });

  describe("a viewer", () => {
    beforeEach(() => server.use(api("get", "/v1/me", me.viewer)));

    it("sees no create actions", async () => {
      renderPage(routes, "/widgets");
      await screen.findByRole("heading", { level: 1, name: "Widgets" }, { timeout: 3000 });
      expect(screen.queryByRole("button", { name: /New widget/ })).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Quick create/i })).not.toBeInTheDocument();
    });

    it("has no Team page in the menu", async () => {
      renderPage(routes, "/");
      const nav = await screen.findByRole("navigation", { name: /main|primary|sidebar/i });
      expect(within(nav).queryByRole("link", { name: "Team" })).not.toBeInTheDocument();
      expect(within(nav).getByRole("link", { name: "Settings" })).toBeInTheDocument();
    });

    it("sees the org settings read-only", async () => {
      renderPage(routes, "/settings");
      expect(await screen.findByLabelText("Name", {}, { timeout: 3000 })).toBeDisabled();
      expect(screen.getByText("Only owners change these settings.")).toBeInTheDocument();
    });
  });

  it("gives an owner the create actions", async () => {
    renderPage(routes, "/widgets");
    expect(
      await screen.findByRole("button", { name: /New widget/ }, { timeout: 3000 }),
    ).toBeEnabled();
  });
});

describe("billing", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("shows the trial, the usage and the plans to subscribe to", async () => {
    renderPage(routes, "/billing");
    expect(await screen.findByText(/Trial until/, { selector: "div" })).toBeInTheDocument();
    expect(screen.getByText("1 of 3")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Subscribe" })).toHaveLength(2);
  });

  it("sends an owner to Stripe Checkout", async () => {
    let sent: unknown;
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    server.use(
      api("post", "/v1/billing/checkout", async (req) => {
        sent = await req.json();
        return { url: "https://checkout.stripe.test/cs_1" };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/billing");
    await user.click((await screen.findAllByRole("button", { name: "Subscribe" }))[1]);
    await vi.waitFor(() =>
      expect(assign).toHaveBeenCalledWith("https://checkout.stripe.test/cs_1"),
    );
    expect(sent).toEqual({ plan: "pro" });
    vi.unstubAllGlobals();
  });

  it("asks for a card first, and offers the trial in rupees", async () => {
    const lk = {
      ...standardPlan,
      id: "lk-standard",
      billing: "paymentslk" as const,
      pricing: "flat" as const,
      unit_amount_cents: 450000,
      currency: "lkr",
    };
    let sent: unknown;
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    server.use(
      api("get", "/v1/billing", {
        ...billingView,
        status: "pending" as const,
        trial_ends_at: undefined,
        plan: "lk-standard",
        plan_detail: lk,
        plans: [lk],
        provider: "paymentslk" as const,
        entitlements: { ...billingView.entitlements, device_limit: 0 },
      }),
      api("post", "/v1/billing/checkout", async (req) => {
        sent = await req.json();
        return { url: "https://payments.lk/c/abc" };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/billing");
    expect(
      await screen.findByText("Add a card to start your 14-day free trial"),
    ).toBeInTheDocument();
    expect(screen.getAllByText(/LKR|Rs/).length).toBeGreaterThan(0);
    expect(screen.queryByText(/per screen/)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Start free trial" }));
    await vi.waitFor(() => expect(assign).toHaveBeenCalledWith("https://payments.lk/c/abc"));
    expect(sent).toEqual({ plan: "lk-standard" });
    vi.unstubAllGlobals();
  });

  it("lists invoices from the provider", async () => {
    server.use(
      api("get", "/v1/billing", {
        ...billingView,
        status: "active" as const,
        trial_ends_at: undefined,
        can_manage: true,
        provider: "paymentslk" as const,
        subscription: { id: "sub_1", cancel_at_period_end: false },
      }),
      api("get", "/v1/billing/invoices", {
        items: [
          {
            id: "in_1",
            number: "NX-0001",
            status: "paid",
            total_cents: 450000,
            currency: "lkr",
            created_at: "2026-10-01T00:00:05Z",
            url: "https://payments.lk/i/in_1",
          },
        ],
      }),
    );
    renderPage(routes, "/billing");
    expect(await screen.findByText("NX-0001")).toBeInTheDocument();
    expect(screen.getByText("Paid")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /View/ })).toHaveAttribute(
      "href",
      "https://payments.lk/i/in_1",
    );
    expect(screen.getByText(/From payments\.lk/)).toBeInTheDocument();
  });

  it("warns every member when payment is late", async () => {
    server.use(
      api("get", "/v1/me", {
        ...me.viewer,
        org: {
          ...me.viewer.org,
          billing: {
            ...me.viewer.org.billing,
            dunning: "locked" as const,
            status: "past_due" as const,
          },
        },
      }),
    );
    renderPage(routes, "/");
    expect(
      await screen.findByText("Payment is late, so editing is paused. Screens keep playing."),
    ).toBeInTheDocument();
    expect(screen.getByText("Ask an owner to settle it.")).toBeInTheDocument();
  });
});

describe("your data", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("deletes the account with the password, and explains a refusal", async () => {
    const bodies: unknown[] = [];
    server.use(
      api("post", "/v1/account/delete", async (req) => {
        const body = await req.json();
        bodies.push(body);
        return bodies.length === 1
          ? problem(409, "last_owner", "You're the only owner of Acme.")
          : { closed_orgs: [] };
      }),
    );
    renderPage(routes, "/security");
    await userEvent.click(
      await screen.findByRole("button", { name: /Delete account/ }, { timeout: 3000 }),
    );
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Password"), "correct horse battery");
    // The owner has an authenticator, so the code is asked for too.
    await userEvent.type(within(dialog).getByLabelText("Authenticator code"), "123456");
    await userEvent.click(within(dialog).getByRole("button", { name: "Delete account" }));
    expect(await within(dialog).findByText("You're the only owner of Acme.")).toBeInTheDocument();
    expect(bodies[0]).toEqual({ password: "correct horse battery", code: "123456" });
  });

  it("downloads the account's data", async () => {
    let asked = false;
    server.use(
      api("get", "/v1/account/export", () => {
        asked = true;
        return {
          exported_at: "2026-09-28T00:00:00Z",
          account: {
            id: "user_1",
            email: "owner@acme.test",
            name: "Ada",
            created_at: "2026-01-01T00:00:00Z",
            password_changed_at: "2026-01-01T00:00:00Z",
            second_factor: true,
          },
          memberships: [],
          sessions: [],
          terms_acceptances: [],
          activity: [],
        };
      }),
    );
    const createObjectURL = vi.fn(() => "blob:export");
    const revokeObjectURL = vi.fn();
    Object.assign(URL, { createObjectURL, revokeObjectURL });
    renderPage(routes, "/security");
    await userEvent.click(
      await screen.findByRole("button", { name: /Download my data/ }, { timeout: 3000 }),
    );
    await vi.waitFor(() => expect(createObjectURL).toHaveBeenCalled());
    expect(asked).toBe(true);
  });
});
