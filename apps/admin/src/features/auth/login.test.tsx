import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { renderPage } from "@/test/render";
import { api, me, problem, server } from "@/test/server";
import { Login } from "./login";
import { Handoff } from "./simple-pages";

let signedIn = false;

function renderLogin() {
  return renderPage(
    [
      { path: "/login", element: <Login /> },
      { path: "/", element: <p>console</p> },
    ],
    "/login",
  );
}

async function signIn(password = "correct horse battery") {
  const user = userEvent.setup();
  renderLogin();
  await user.type(await screen.findByLabelText("Email"), "owner@acme.test");
  await user.type(screen.getByLabelText("Password"), password);
  await user.click(screen.getByRole("button", { name: "Sign in" }));
  return user;
}

describe("Login", () => {
  beforeEach(() => {
    signedIn = false;
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
    server.use(
      api("get", "/v1/me", () =>
        signedIn ? me.owner : problem(401, "unauthenticated", "Sign in first."),
      ),
    );
  });
  afterEach(() => {
    delete window.__NEXIQ__;
  });

  it("asks for the second factor, then opens the console", async () => {
    let sent: unknown;
    server.use(
      api("post", "/v1/auth/login", { status: "mfa_required", challenge: "ch_1" }),
      api("post", "/v1/auth/mfa", async (req) => {
        sent = await req.json();
        signedIn = true;
        return { status: "signed_in" as const };
      }),
    );
    const user = await signIn();
    expect(await screen.findByText("Enter the code from your authenticator app.")).toBeVisible();
    await user.type(screen.getByLabelText("Authentication code"), "123456");
    await user.click(screen.getByRole("button", { name: "Continue" }));

    expect(await screen.findByText("console")).toBeInTheDocument();
    expect(sent).toEqual({ challenge: "ch_1", code: "123456" });
  });

  it("takes a recovery code instead", async () => {
    let sent: unknown;
    server.use(
      api("post", "/v1/auth/login", { status: "mfa_required", challenge: "ch_1" }),
      api("post", "/v1/auth/mfa", async (req) => {
        sent = await req.json();
        signedIn = true;
        return { status: "signed_in" as const };
      }),
    );
    const user = await signIn();
    await user.click(await screen.findByRole("button", { name: "Use a recovery code instead" }));
    await user.type(screen.getByLabelText("Recovery code"), " aaaa-bbbb ");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText("console")).toBeInTheDocument();
    expect(sent).toEqual({ challenge: "ch_1", recovery_code: "aaaa-bbbb" });
  });

  it("sets up an authenticator and shows the recovery codes once", async () => {
    server.use(
      api("post", "/v1/auth/login", { status: "mfa_enrollment_required", challenge: "ch_2" }),
      api("post", "/v1/auth/mfa/enroll", {
        secret: "JBSWY3DPEHPK3PXP",
        otpauth_uri: "otpauth://totp/NEXIQ:owner@acme.test?secret=JBSWY3DPEHPK3PXP",
      }),
      api("post", "/v1/auth/mfa/enroll/confirm", () => {
        signedIn = true;
        return { status: "signed_in" as const, recovery_codes: ["aaaa-bbbb", "cccc-dddd"] };
      }),
    );
    const user = await signIn();
    expect(await screen.findByText("JBSWY3DPEHPK3PXP")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Code"), "654321");
    await user.click(screen.getByRole("button", { name: "Turn on and sign in" }));

    expect(await screen.findByText("aaaa-bbbb")).toBeInTheDocument();
    expect(screen.queryByText("console")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "I saved them" }));
    expect(await screen.findByText("console")).toBeInTheDocument();
  });

  it("carries a handed-over sign-in into setting up the second factor", async () => {
    server.use(
      api("post", "/v1/auth/handoff", { status: "mfa_enrollment_required", challenge: "ch_3" }),
      api("post", "/v1/auth/mfa/enroll", {
        secret: "KRSXG5CTMVRXEZLU",
        otpauth_uri: "otpauth://totp/NEXIQ:ada@cafe.test?secret=KRSXG5CTMVRXEZLU",
      }),
    );
    window.history.replaceState(null, "", "/auth/handoff?code=abc");
    renderPage(
      [
        { path: "/auth/handoff", element: <Handoff /> },
        { path: "/login", element: <Login /> },
        { path: "/", element: <p>console</p> },
      ],
      "/auth/handoff?code=abc",
    );
    expect(await screen.findByText("KRSXG5CTMVRXEZLU")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Turn on and sign in" })).toBeVisible();
  });

  it("shows why a sign-in failed", async () => {
    server.use(
      api("post", "/v1/auth/login", () =>
        problem(401, "invalid_credentials", "Wrong email or password."),
      ),
    );
    await signIn("wrong password!");
    expect(await screen.findByText("Wrong email or password.")).toBeInTheDocument();
  });

  it("starts over when the challenge has expired", async () => {
    server.use(
      api("post", "/v1/auth/login", { status: "mfa_required", challenge: "ch_1" }),
      api("post", "/v1/auth/mfa", () =>
        problem(401, "challenge_invalid", "That sign-in expired. Start again."),
      ),
    );
    const user = await signIn();
    await user.type(await screen.findByLabelText("Authentication code"), "123456");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText("That sign-in expired. Start again.")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
  });

  it("sends a tenant visitor without a domain to the right address", async () => {
    window.__NEXIQ__ = undefined;
    renderLogin();
    expect(await screen.findByText("Open your organization's address")).toBeInTheDocument();
  });
});
