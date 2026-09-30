import { defineConfig, devices } from "@playwright/test";

// The browser suite runs against the real cloud with the consoles embedded
// (e2e/serve.sh), so it covers the Go web handler, host routing, cookies
// and the content security policy as production serves them.
const port = Number(process.env.E2E_PORT ?? 8787);

export default defineConfig({
  testDir: "e2e",
  outputDir: "e2e/.results",
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  timeout: 45_000,
  expect: { timeout: 10_000 },
  reporter: process.env.CI
    ? [["github"], ["list"], ["html", { open: "never", outputFolder: "e2e/.report" }]]
    : "list",
  use: {
    ...devices["Desktop Chrome"],
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "setup", testMatch: /global\.setup\.ts/ },
    { name: "consoles", testMatch: /\.spec\.ts/, dependencies: ["setup"] },
  ],
  webServer: {
    command: "bash e2e/serve.sh",
    url: `http://127.0.0.1:${port + 1000}/readyz`,
    reuseExistingServer: !process.env.CI,
    timeout: 240_000,
    stdout: "pipe",
    stderr: "pipe",
  },
});
