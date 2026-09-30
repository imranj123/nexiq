import AxeBuilder from "@axe-core/playwright";
import { test as base, expect, type Page } from "@playwright/test";
import crypto from "node:crypto";

export { expect };

const port = Number(process.env.E2E_PORT ?? 8787);
const mailpit = process.env.MAILPIT_URL ?? "http://localhost:8025";

/** A console's address: the platform (admin), sign-in (app) or an organization. */
export function at(host: string, path = "/"): string {
  return `http://${host}.nexiq.localhost:${port}${path}`;
}

export const password = {
  demo: "nexiq-demo-password",
  staff: "nexiq-e2e-staff-password",
};
export const ownerSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP";

export const auth = {
  staff: "e2e/.auth/staff.json",
  owner: "e2e/.auth/owner.json",
  viewer: "e2e/.auth/viewer.json",
};

/** The authenticator code for a secret right now (RFC 6238, SHA-1, 30 s). */
export function totp(secret: string, at = Date.now()): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secret.replace(/=+$/, "").toUpperCase())
    bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const h = crypto.createHmac("sha1", key).update(counter).digest();
  const o = h[h.length - 1] & 0xf;
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, "0");
}

/** Signs in on the page's console; answers the second factor if asked. */
export async function signIn(page: Page, email: string, pass: string, secret?: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(pass);
  await page.getByRole("button", { name: "Sign in" }).click();
  if (secret) {
    await page.getByLabel("Authentication code").fill(totp(secret));
    await page.getByRole("button", { name: "Continue" }).click();
  }
}

/** Sets up an authenticator at a forced enrollment; returns its secret. */
export async function enrollMFA(page: Page): Promise<string> {
  await expect(page.getByText("Set up two-step sign-in")).toBeVisible();
  const secret = (await page.locator("code").first().textContent())!.trim();
  await page.getByLabel("Code", { exact: true }).fill(totp(secret));
  await page.getByRole("button", { name: "Turn on and sign in" }).click();
  await expect(page.getByRole("list", { name: "Recovery codes" })).toBeVisible();
  await page.getByRole("button", { name: "I saved them" }).click();
  return secret;
}

/** The newest email to an address, waiting for the worker to send it. */
export async function latestMail(to: string): Promise<{ subject: string; text: string }> {
  const query = encodeURIComponent(`to:"${to}"`);
  for (let i = 0; i < 60; i++) {
    const res = await fetch(`${mailpit}/api/v1/search?query=${query}&limit=1`);
    const list = (await res.json()) as { messages: { ID: string; Subject: string }[] };
    if (list.messages?.length) {
      const m = await fetch(`${mailpit}/api/v1/message/${list.messages[0].ID}`);
      const body = (await m.json()) as { Subject: string; Text: string };
      return { subject: body.Subject, text: body.Text };
    }
    await new Promise((r) => setTimeout(r, 500));
  }
  throw new Error(`no email to ${to} in Mailpit (${mailpit})`);
}

export function linkIn(text: string, path: string): string {
  const found = text.match(new RegExp(`https?://\\S*${path}\\S*`));
  if (!found) throw new Error(`no ${path} link in:\n${text}`);
  return found[0];
}

/** Fails the page on serious or critical accessibility problems. */
export async function expectAccessible(page: Page) {
  // axe brings its own, newer playwright-core; its Page type differs from
  // @playwright/test's, but the calls it makes are the same.
  type AxePage = ConstructorParameters<typeof AxeBuilder>[0]["page"];
  const { violations } = await new AxeBuilder({ page: page as unknown as AxePage })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  const bad = violations.filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(
    bad.map(
      (v) =>
        `${v.id} (${v.impact}): ${v.help} — ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`,
    ),
  ).toEqual([]);
}

/**
 * Every test fails on a content security policy violation or an uncaught
 * error in any page it opened: the consoles run under a strict policy, and a
 * library that injects an inline style would break silently in production.
 */
export const test = base.extend<{ guard: void }>({
  guard: [
    async ({ context }, use) => {
      const problems: string[] = [];
      await context.exposeBinding("__nexiqCSP", (_src, v: string) => problems.push(`CSP: ${v}`));
      await context.addInitScript(() => {
        document.addEventListener("securitypolicyviolation", (e) =>
          (window as unknown as { __nexiqCSP: (v: string) => void }).__nexiqCSP(
            `${e.violatedDirective} blocked ${e.blockedURI || "inline"} (${e.sourceFile}:${e.lineNumber})`,
          ),
        );
      });
      const watch = (page: Page) => {
        page.on("pageerror", (err) => problems.push(`uncaught: ${err.message}`));
        page.on("console", (m) => {
          if (m.type() === "error" && /Content.Security.Policy/i.test(m.text()))
            problems.push(`CSP: ${m.text()}`);
        });
      };
      context.pages().forEach(watch);
      context.on("page", watch);
      await use();
      expect(problems).toEqual([]);
    },
    { auto: true },
  ],
});
