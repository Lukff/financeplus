import { defineConfig } from "@playwright/test";

// The frontend runs on the Vite dev server with in-memory mock bindings (VITE_MOCK_BINDINGS=1):
// no Go, no window. Locally on Windows the installed Edge is used, so no browser is downloaded; set
// PW_CHANNEL=chrome (or leave it empty after `npx playwright install chromium`) elsewhere.
const channel = process.env.PW_CHANNEL ?? (process.platform === "win32" ? "msedge" : undefined);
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
