import type { Page } from "@playwright/test";
import { at, auth, expect, test } from "./support";

test.use({ storageState: auth.owner });

/** Calls the API as the signed-in page, as another tab of the same person would. */
async function call<T>(page: Page, method: string, path: string, body?: unknown): Promise<T> {
  return page.evaluate(
    async ({ method, path, body }) => {
      const res = await fetch(path, {
        method,
        headers: { "Content-Type": "application/json", "X-Requested-With": "nexiq" },
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
      return (await res.json()) as T;
    },
    { method, path, body },
  );
}

async function newPlaylist(page: Page, name: string): Promise<string> {
  await page.goto(at("acme", "/playlists"));
  const created = await call<{ id: string }>(page, "POST", "/v1/playlists", {
    name,
    items: [{ kind: "layout", duration_sec: 8, layout: { title: "Hello" } }],
  });
  return created.id;
}

test("a change someone else made first asks to reload", async ({ page }) => {
  const id = await newPlaylist(page, `Conflict ${Date.now()}`);
  await page.goto(at("acme", `/playlists/${id}`));
  const name = page.getByLabel("Name");
  await expect(name).toBeVisible();

  // Someone else renames it while this editor is open.
  await call(page, "PATCH", `/v1/playlists/${id}`, { name: "Their name" });

  await name.fill("My name");
  await page.getByRole("button", { name: "Save" }).click();
  const dialog = page.getByRole("alertdialog", { name: "Changed by someone else" });
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Reload" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByLabel("Name")).toHaveValue("Their name");
});

test("screens get a playlist's edits only once it is published again", async ({ page }) => {
  const id = await newPlaylist(page, `Publish ${Date.now()}`);
  await page.goto(at("acme", `/playlists/${id}`));
  const header = page.locator("header, main").first();
  await expect(page.getByText("Draft", { exact: true }).first()).toBeVisible();

  await page.getByRole("button", { name: "Publish" }).click();
  await expect(page.getByText("Published", { exact: true }).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Publish" })).toBeDisabled();

  await page.getByLabel("Name").fill("Edited after publishing");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(header.getByText("Unpublished changes")).toBeVisible();
  await expect(page.getByRole("button", { name: "Publish" })).toBeEnabled();
});

test.describe("Labs features", () => {
  test("are off until NEXIQ turns them on for the organization", async ({ page, browser }) => {
    await page.goto(at("acme", "/walls"));
    await expect(page.getByText("Not turned on")).toBeVisible();
    await expect(page.getByRole("link", { name: "Video walls" })).toHaveCount(0);

    const staff = await browser.newContext({ storageState: auth.staff });
    const console = await staff.newPage();
    try {
      await console.goto(at("admin", "/orgs"));
      await console.getByText("Acme Coffee").click();
      const walls = console.getByRole("switch", { name: "Video walls" });
      await expect(walls).not.toBeChecked();
      await walls.click();
      await expect(walls).toBeChecked();

      await page.reload();
      await expect(page.getByRole("link", { name: "Video walls" })).toBeVisible();
      await expect(page.getByRole("heading", { level: 1, name: "Video walls" })).toBeVisible();
      await expect(page.getByText("Not turned on")).toHaveCount(0);

      // Back off, so the other specs see the organization as they expect.
      await walls.click();
      await expect(walls).not.toBeChecked();
    } finally {
      await staff.close();
    }
  });
});
