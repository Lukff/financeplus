import { defineConfig } from "@playwright/test";

// The frontend runs with in-memory mock bindings (VITE_MOCK_BINDINGS=1): no Go, no window. By default
// it is built into .e2e-dist and served by `vite preview` (about 28 requests per page instead of
// ~420 on the dev server, so much faster). E2E_DEV=1 runs the Vite dev server instead (debugging). Tests use Playwright's bundled Chromium (`pnpm exec playwright install chromium`).
// Do NOT default to the installed Edge or Chrome on Windows: every launch of a full branded browser
// with a fresh profile makes a failed Windows logon (its blank-password check), and parallel runs
// hit the account lockout threshold and lock the user out of the machine.
const channel = process.env.PW_CHANNEL || undefined;
// E2E_PORT lets parallel runs (several agents at once) use their own dev server.
const port = Number(process.env.E2E_PORT) || 9247;
// Playwright's default is half of the logical cores, which opens many Chromium instances at once
// and saturates the CPU. Capped at 4; override with PW_WORKERS when a quieter or faster run is
// wanted.
const devServer = process.env.E2E_DEV === "1";
const workers = Number(process.env.PW_WORKERS) || 4;

export default defineConfig({
  testDir: "./e2e",
  // A forgotten test.only would turn the required check green after running a single test.
  forbidOnly: !!process.env.CI,
  fullyParallel: true,
  workers,
  reporter: process.env.CI ? "github" : "list",
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel,
    locale: "pt-BR",
    // Tracing is off by default: "retain-on-failure" records every test (thousands of .trace, .jpeg
    // and .network file writes) and slows the whole run. To debug a failure run with
    // PW_TRACE=retain-on-failure (or on-first-retry).
    trace: (process.env.PW_TRACE as "off" | "on" | "retain-on-failure" | "on-first-retry" | undefined) || "off",
  },
  webServer: {
    command: devServer
      ? `pnpm exec vite --port ${port} --strictPort`
      : `pnpm exec vite build --outDir .e2e-dist --emptyOutDir && pnpm exec vite preview --outDir .e2e-dist --host 127.0.0.1 --port ${port} --strictPort`,
    env: { VITE_MOCK_BINDINGS: "1", WAILS_VITE_PORT: String(port) },
    url: `http://127.0.0.1:${port}`,
    reuseExistingServer: !process.env.CI,
    timeout: 180_000,
  },
});
