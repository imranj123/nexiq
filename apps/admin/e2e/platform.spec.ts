import { at, auth, enrollMFA, expect, latestMail, linkIn, signIn, test } from "./support";

test.use({ storageState: auth.staff });

const run = Date.now().toString(36);

test("a new organization's owner goes from the invite email to the onboarding checklist", async ({
  page,
  browser,
}) => {
  const owner = `owner-${run}@globex.test`;
  await page.goto(at("admin", "/orgs"));
  await page.getByRole("button", { name: "New organization" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Name").fill(`Globex ${run}`);
  await expect(dialog.getByText(/available/i)).toBeVisible();
  await dialog.getByRole("button", { name: "Next" }).click();
  await dialog.getByRole("button", { name: "Next" }).click();
  await dialog.getByLabel("Owner's email").fill(owner);
  await dialog.getByRole("button", { name: "Create and invite" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: new RegExp(`Globex ${run}`) }),
  ).toBeVisible();

  const mail = await latestMail(owner);
  const invite = linkIn(mail.text, "/invite");

  // The owner, in a browser of their own.
  const ctx = await browser.newContext();
  const tab = await ctx.newPage();
  await tab.goto(invite);
  await expect(tab.getByText(`Join Globex ${run}`)).toBeVisible();
  await tab.getByLabel("Your name").fill("Gabe Owner");
  await tab.getByLabel("Choose a password").fill("globex-owner-password");
  await tab.getByRole("button", { name: "Accept invitation" }).click();
  await signIn(tab, owner, "globex-owner-password");
  // Owners always need a second factor.
  await enrollMFA(tab);
  await expect(tab.getByText("Get your screens playing")).toBeVisible();
  await expect(tab.getByText("Invite a teammate")).toBeVisible();
  await ctx.close();
});

test("a support session opens the organization's console with a banner", async ({ page }) => {
  await page.goto(at("admin", "/orgs"));
  await page.getByRole("cell", { name: /Acme Coffee/ }).click();
  await page.getByRole("button", { name: "Support session" }).click();
  await page.getByLabel("Reason").fill("E2E-1: checking the playlists");
  const [tab] = await Promise.all([
    page.context().waitForEvent("page"),
    page.getByRole("button", { name: "Start support session" }).click(),
  ]);
  await expect(
    tab.getByText(/Support session: you are in Acme Coffee as NEXIQ staff/),
  ).toBeVisible();
  expect(tab.url()).not.toContain("code=");
  await expect(tab.getByRole("heading", { level: 1, name: "Screens" })).toBeVisible();
});

test("a changed address redirects from the old one", async ({ page }) => {
  const slug = `initech-${run}`;
  await page.goto(at("admin", "/orgs"));
  const created = await page.evaluate(
    async ({ slug }) => {
      const res = await fetch("/v1/platform/orgs", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Requested-With": "nexiq" },
        body: JSON.stringify({
          name: "Initech",
          slug,
          plan: "standard",
          owner_email: `boss@${slug}.test`,
        }),
      });
      return (await res.json()) as { org: { id: string } };
    },
    { slug },
  );
  await page.goto(at("admin", `/orgs/${created.org.id}`));
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("menuitem", { name: "Change address" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Address").fill(`${slug}-2`);
  await expect(dialog.getByText(/available/i)).toBeVisible();
  await dialog.getByRole("button", { name: "Change address" }).click();
  await expect(page.getByText(`${slug}-2`).first()).toBeVisible();

  // Old links and bookmarks keep working, path and query included.
  const res = (await page.goto(at(slug, "/playlists?x=1")))!;
  expect(page.url()).toBe(at(`${slug}-2`, "/playlists?x=1"));
  expect((await res.request().redirectedFrom()?.response())?.status()).toBe(301);
});
