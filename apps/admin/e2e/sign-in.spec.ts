import { at, expect, password, signIn, test } from "./support";

test("a member signs in at their organization's address and out again", async ({ page }) => {
  await page.goto(at("acme", "/playlists"));
  await signIn(page, "publisher@acme.test", password.demo);
  // Back where they were going.
  await expect(page.getByRole("heading", { level: 1, name: "Playlists" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Playlists" })).toBeVisible();
  await page.getByRole("button", { name: "Account menu" }).click();
  await page.getByRole("menuitem", { name: "Sign out" }).click();
  await expect(page.getByLabel("Email")).toBeVisible();
});

test("app. signs in and hands over to the chosen organization", async ({ page }) => {
  await page.goto(at("app"));
  await signIn(page, "editor@acme.test", password.demo);
  await page
    .getByRole("list", { name: "Your organizations" })
    .getByText("Acme Coffee", { exact: true })
    .click();
  await page.waitForURL(at("acme", "/"));
  await expect(page.getByRole("heading", { level: 1, name: "Screens" })).toBeVisible();
  // The handoff code never stays in the address bar or history.
  expect(page.url()).not.toContain("code=");
});

test("members can't sign in to the platform console", async ({ page }) => {
  await page.goto(at("admin"));
  await signIn(page, "owner@acme.test", password.demo);
  // Exact: the toast's screen-reader announcement repeats the text.
  await expect(page.getByText("The email or password is wrong.", { exact: true })).toBeVisible();
});

test("an address nobody owns is a 404 without a sign-in form", async ({ page }) => {
  const res = await page.goto(at("nobody-here"));
  expect(res?.status()).toBe(404);
  await expect(page.getByLabel("Email")).toHaveCount(0);
});

test("the consoles are served under a strict content security policy", async ({ page }) => {
  for (const host of ["admin", "app", "acme"]) {
    const res = (await page.goto(at(host)))!;
    const csp = res.headers()["content-security-policy"];
    expect(csp, host).toContain("script-src 'self'");
    expect(csp, host).toMatch(/style-src 'self' 'nonce-[\w+/=-]+'/);
    expect(res.headers()["cache-control"], host).toBe("no-store");
  }
});
