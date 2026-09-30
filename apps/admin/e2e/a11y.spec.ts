import { at, auth, expect, expectAccessible, test } from "./support";

test.describe("an organization's console", () => {
  test.use({ storageState: auth.owner });
  for (const [path, heading] of [
    ["/", "Screens"],
    ["/playlists", "Playlists"],
    ["/content", "Content"],
    ["/schedule", "Schedule"],
    ["/reports", "Reports"],
    ["/team", "Team"],
    ["/settings", "Settings"],
    ["/security", "Security"],
  ]) {
    test(`${path} is accessible`, async ({ page }) => {
      await page.goto(at("acme", path));
      await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
      await expectAccessible(page);
    });
  }
});

test.describe("the platform console", () => {
  test.use({ storageState: auth.staff });
  for (const [path, heading] of [
    ["/", "Overview"],
    ["/orgs", "Organizations"],
    ["/inventory", "Inventory"],
    ["/audit", "Audit"],
  ]) {
    test(`${path} is accessible`, async ({ page }) => {
      await page.goto(at("admin", path));
      await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
      await expectAccessible(page);
    });
  }
});

test("sign-in is accessible", async ({ page }) => {
  await page.goto(at("app"));
  await expect(page.getByLabel("Email")).toBeVisible();
  await expectAccessible(page);
});
