import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { at, auth, expect, test } from "./support";

// A simulated screen (daemon/cmd/nexiq-sim: the real device agent on fake
// hardware) connects to the cloud under test, and someone adds it in the
// console by the code it shows.

const port = Number(process.env.E2E_PORT ?? 8787);
const statusAddr = `127.0.0.1:${port + 2000}`;
const daemon = fileURLToPath(new URL("../../../daemon", import.meta.url));

interface SimScreen {
  device_id: string;
  online: boolean;
  claimed: boolean;
  org?: string;
  pairing_code?: string;
}

let sim: ChildProcess | undefined;
let dataDir = "";

async function screens(): Promise<SimScreen[]> {
  const res = await fetch(`http://${statusAddr}/devices`);
  if (!res.ok) throw new Error(`nexiq-sim status: ${res.status}`);
  return (await res.json()) as SimScreen[];
}

async function screen(): Promise<SimScreen | undefined> {
  return (await screens().catch(() => []))[0];
}

test.beforeAll(async () => {
  test.setTimeout(180_000);
  dataDir = fs.mkdtempSync(path.join(os.tmpdir(), "nexiq-sim-e2e-"));
  const bin = path.join(dataDir, "nexiq-sim");
  execFileSync("go", ["build", "-o", bin, "./cmd/nexiq-sim"], { cwd: daemon, stdio: "inherit" });
  sim = spawn(
    bin,
    [
      "-cloud",
      `ws://127.0.0.1:${port}/v1/connect`,
      "-insecure",
      "-n",
      "1",
      "-data",
      dataDir,
      "-status",
      statusAddr,
    ],
    { stdio: ["ignore", "inherit", "inherit"] },
  );
});

test.afterAll(() => {
  sim?.kill("SIGTERM");
  if (dataDir) fs.rmSync(dataDir, { recursive: true, force: true });
});

test.use({ storageState: auth.owner });

test("a screen is added by the code it shows, and shows online", async ({ page }) => {
  await expect
    .poll(async () => (await screen())?.pairing_code ?? "", { timeout: 30_000 })
    .toMatch(/^\w{4}-?\w{4}$/);
  const { device_id: id, pairing_code: code } = (await screen())!;

  await page.goto(at("acme", "/"));
  await expect(page.getByRole("heading", { level: 1, name: "Screens" })).toBeVisible();
  await page.getByRole("button", { name: "Add screen" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Add a screen" });
  await dialog.getByLabel("Pairing code").fill(code!);
  await dialog.getByLabel("Name (optional)").fill("Simulated lobby");
  await dialog.getByRole("button", { name: "Add screen" }).click();

  await expect(page).toHaveURL(at("acme", `/screens/${id}`));
  const heading = page.getByRole("heading", { level: 1, name: /Simulated lobby/ });
  await expect(heading).toBeVisible();
  await expect(heading.getByText("Online", { exact: true })).toBeVisible();

  // The screen heard it too: it left the pairing screen for the organization.
  await expect.poll(async () => (await screen())?.claimed).toBe(true);
  expect((await screen())?.pairing_code).toBeFalsy();

  // Leave the organization as the other specs expect it.
  await page.evaluate(async (id) => {
    const res = await fetch(`/v1/devices/${id}`, {
      method: "DELETE",
      headers: { "X-Requested-With": "nexiq" },
    });
    if (!res.ok) throw new Error(`delete: ${res.status}`);
  }, id);
});
