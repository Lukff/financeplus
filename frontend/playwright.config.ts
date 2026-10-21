import { defineConfig } from "@playwright/test";

// The frontend runs on the Vite dev server with in-memory mock bindings (VITE_MOCK_BINDINGS=1):
// no Go, no window. Tests use Playwright's bundled Chromium (`npx playwright install chromium`).
// Do NOT default to the installed Edge or Chrome on Windows: every launch of a full branded browser
// with a fresh profile makes a failed Windows logon (its blank-password check), and parallel runs
// hit the account lockout threshold and lock the user out of the machine.
const channel = process.env.PW_CHANNEL || undefined;
const port = 9247;

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  reporter: process.env.CI ? "github" : "list",
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel,
    locale: "pt-BR",
    trace: "retain-on-failure",
  },
  webServer: {
    command: `npx vite --port ${port} --strictPort`,
    env: { VITE_MOCK_BINDINGS: "1", WAILS_VITE_PORT: String(port) },
    url: `http://127.0.0.1:${port}`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
});
