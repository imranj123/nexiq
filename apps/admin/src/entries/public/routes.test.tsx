import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { renderPage } from "@/test/render";
import { api, me, problem, server } from "@/test/server";
import { routes } from "./routes";

const account = { ...me.owner, scope: "account" as const, role: undefined, org: undefined };

describe("public app", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "public", app_url: "", admin_url: "" };
    server.use(api("get", "/v1/me", () => problem(401, "unauthenticated", "Sign in first.")));
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it.each([
    ["/login", "Sign in"],
    ["/find", "Find your organizations"],
    ["/forgot-password", "Reset your password"],
    ["/terms", "Terms of service"],
    ["/privacy", "Privacy"],
  ])("renders %s", async (path, title) => {
    renderPage(routes, path);
    expect(
      await screen.findByText(title, { selector: "h1, [data-slot=card-title]" }),
    ).toBeInTheDocument();
  });

  it("emails the list of organizations without saying whether any exist", async () => {
    let sent: unknown;
    server.use(
      api("post", "/v1/auth/find-workspaces", async (req) => {
        sent = await req.json();
        return new Response(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/find");
    await user.type(await screen.findByLabelText("Email"), "someone@example.test");
    await user.click(screen.getByRole("button", { name: "Email me the list" }));
    expect(
      await screen.findByText(
        "If someone@example.test belongs to any organization, we emailed it the list.",
      ),
    ).toBeInTheDocument();
    expect(sent).toEqual({ email: "someone@example.test" });
  });

  it("lets an account choose an organization", async () => {
    server.use(
      api("get", "/v1/me", account),
      api("get", "/v1/account/orgs", [
        { org: me.owner.org, role: "owner", url: "http://acme.nexiq.localhost/" },
      ]),
    );
    renderPage(routes, "/");
    expect(await screen.findByText("Choose an organization")).toBeInTheDocument();
    expect(await screen.findByText("Acme")).toBeInTheDocument();
  });

  it("asks which organization adds a screen from its claim link", async () => {
    server.use(
      api("get", "/v1/me", account),
      api("get", "/v1/account/orgs", [
        { org: me.owner.org, role: "owner", url: "http://acme.nexiq.localhost/" },
      ]),
    );
    renderPage(routes, "/claim?c=tok_0123456789abcdef");
    expect(await screen.findByText("Add the screen to…")).toBeInTheDocument();
    expect(await screen.findByText("Acme")).toBeInTheDocument();
  });
});

describe("signup", () => {
  beforeEach(() => {
    window.__NEXIQ__ = {
      kind: "public",
      app_url: "",
      admin_url: "",
      signup: { terms_version: "2026-09-01" },
    };
    server.use(api("get", "/v1/me", () => problem(401, "unauthenticated", "Sign in first.")));
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("creates a pending signup and says where the link went", async () => {
    let sent: Record<string, unknown> = {};
    server.use(
      api("get", "/v1/signup/slugs/{slug}", (_req, params) => ({
        slug: params.slug ?? "",
        available: true,
      })),
      api("post", "/v1/signup", async (req) => {
        sent = (await req.json()) as Record<string, unknown>;
        return { email: "ada@cafe.test" };
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/signup");
    await user.type(await screen.findByLabelText("Your name"), "Ada");
    await user.type(screen.getByLabelText("Work email"), "ada@cafe.test");
    await user.type(screen.getByLabelText("Password"), "a long enough passphrase");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await user.type(await screen.findByLabelText("Organization"), "Ada's Café");
    expect(screen.getByLabelText("Address")).toHaveValue("ada-s-cafe");
    expect(await screen.findByText("Available")).toBeInTheDocument();
    // One plan: no plan step, straight to the review.
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText("ada-s-cafe", { exact: false })).toBeInTheDocument();
    const create = screen.getByRole("button", { name: "Create organization" });
    expect(create).toBeDisabled();
    await user.click(screen.getByLabelText(/I accept the/));
    await user.click(create);
    expect(await screen.findByText(/We sent a link to ada@cafe.test/)).toBeInTheDocument();
    expect(sent).toMatchObject({
      email: "ada@cafe.test",
      slug: "ada-s-cafe",
      plan: "standard",
      accept_terms: true,
      terms_version: "2026-09-01",
    });
  });

  it("goes back a step and keeps what was typed", async () => {
    const user = userEvent.setup();
    renderPage(routes, "/signup");
    await user.type(await screen.findByLabelText("Your name"), "Ada");
    await user.type(screen.getByLabelText("Work email"), "ada@cafe.test");
    await user.type(screen.getByLabelText("Password"), "a long enough passphrase");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByRole("img", { name: "Step 2 of 3" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Back" }));
    expect(await screen.findByLabelText("Your name")).toHaveValue("Ada");
  });

  it("says signup is closed when the cloud has it off", async () => {
    window.__NEXIQ__ = { kind: "public", app_url: "", admin_url: "" };
    renderPage(routes, "/signup");
    expect(await screen.findByText("Signing up is closed")).toBeInTheDocument();
  });

  it("offers signup from the sign-in page", async () => {
    renderPage(routes, "/login");
    expect(await screen.findByRole("link", { name: "Create an organization" })).toHaveAttribute(
      "href",
      "/signup",
    );
  });
});
