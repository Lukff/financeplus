import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { paraglideVitePlugin } from "@inlang/paraglide-js";
import { playwright } from "@vitest/browser-playwright";

// Separate from vite.config.ts: no Wails plugin, no mock bindings. Two projects:
// - unit: pure TS logic in Node (*.test.ts).
// - components: one design-system component in real Chromium (*.browser.test.ts): focus, top layer,
//   computed CSS. Playwright's bundled Chromium, headless; never set a `channel` (see AGENTS.md).
const alias = { $lib: fileURLToPath(new URL("./src/lib", import.meta.url)) };

export default defineConfig({
  test: {
    projects: [
      {
        resolve: { alias },
        test: {
          name: "unit",
          include: ["src/**/*.test.ts"],
          exclude: ["**/node_modules/**", "**/*.browser.test.ts"],
        },
      },
      {
        resolve: { alias },
        plugins: [
          svelte(),
          // Same Paraglide setup as the app (vite.config.ts): in-memory locale with PT-BR fallback.
          paraglideVitePlugin({
            project: "./project.inlang",
            outdir: "./src/lib/paraglide",
            strategy: ["globalVariable", "baseLocale"],
          }),
        ],
        test: {
          name: "components",
          include: ["src/**/*.browser.test.ts"],
          setupFiles: ["./src/test/browser-setup.ts"],
          browser: {
            enabled: true,
            headless: true,
            provider: playwright({ contextOptions: { locale: "pt-BR" } }),
            instances: [{ browser: "chromium" }],
            viewport: { width: 1280, height: 800 },
          },
        },
      },
    ],
  },
});
