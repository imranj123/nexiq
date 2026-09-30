import { at, auth, enrollMFA, expect, ownerSecret, password, signIn, test } from "./support";

// Signs in once per role and keeps the sessions, so the specs start signed
// in (a second factor can't be reused within its 30 seconds anyway).

test("staff set up an authenticator at first sign-in", async ({ page }) => {
  await page.goto(at("admin"));
  await expect(page.getByText("Platform console")).toBeVisible();
  await signIn(page, "staff@nexiq.test", password.staff);
  await enrollMFA(page);
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  await page.context().storageState({ path: auth.staff });
});

test("an owner signs in with an authenticator", async ({ page }) => {
  await page.goto(at("acme"));
  await signIn(page, "owner@acme.test", password.demo, ownerSecret);
  await expect(page.getByRole("heading", { level: 1, name: "Screens" })).toBeVisible();
  const cookies = await page.context().cookies();
  const session = cookies.find((c) => c.name === "__Host-nexiq_session");
  expect(session).toMatchObject({ httpOnly: true, secure: true, domain: "acme.nexiq.localhost" });
  await page.context().storageState({ path: auth.owner });
});

test("a viewer signs in", async ({ page }) => {
  await page.goto(at("acme"));
  await signIn(page, "viewer@acme.test", password.demo);
  await expect(page.getByRole("heading", { level: 1, name: "Screens" })).toBeVisible();
  await page.context().storageState({ path: auth.viewer });
});
