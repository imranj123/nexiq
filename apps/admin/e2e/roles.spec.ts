import { at, auth, expect, test } from "./support";

test.use({ storageState: auth.viewer });

test("a viewer sees no create actions", async ({ page }) => {
  await page.goto(at("acme", "/widgets"));
  await expect(page.getByRole("heading", { level: 1, name: "Widgets" })).toBeVisible();
  await expect(page.getByRole("button", { name: /New widget/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Quick create" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Team" })).toHaveCount(0);
});

test("the API refuses a viewer's change", async ({ page }) => {
  await page.goto(at("acme"));
  const status = await page.evaluate(async () => {
    const res = await fetch("/v1/widgets", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Requested-With": "nexiq" },
      body: JSON.stringify({ name: "Nope", type: "clock", config: {} }),
    });
    return res.status;
  });
  expect(status).toBe(403);
});

test("a call without the CSRF header is refused", async ({ page }) => {
  await page.goto(at("acme"));
  const status = await page.evaluate(async () => {
    const res = await fetch("/v1/auth/logout", { method: "POST" });
    return res.status;
  });
  expect(status).toBe(403);
});
