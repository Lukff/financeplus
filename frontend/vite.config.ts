import { closeSync, openSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { paraglideVitePlugin } from "@inlang/paraglide-js";
import wails from "@wailsio/runtime/plugins/vite";

// VITE_MOCK_BINDINGS=1 swaps the generated Wails bindings for in-memory mocks, so the frontend
// runs in a plain browser (and under Playwright).
const mockBindings = process.env.VITE_MOCK_BINDINGS === "1";

export default defineConfig({
  // Lets code that listens to Wails events use a DOM event instead when the bindings are mocked.
  define: { __MOCK_BINDINGS__: JSON.stringify(mockBindings) },
  resolve: {
    alias: [
      { find: "$lib", replacement: fileURLToPath(new URL("./src/lib", import.meta.url)) },
      {
        find: /^\$bindings$/,
        replacement: fileURLToPath(
          new URL(
            mockBindings ? "./src/mocks/services.ts" : "./bindings/financeplus/services/index.ts",
            import.meta.url,
          ),
        ),
      },
    ],
  },
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [
    svelte(),
    wails("./bindings"),
    {
      // The Go embed (`all:frontend/dist`) needs the folder to exist on a fresh clone, so a
      // .gitkeep is committed. Vite empties the folder on each build; put it back.
      name: "keep-dist-gitkeep",
      apply: "build",
      closeBundle() {
        closeSync(openSync(fileURLToPath(new URL("./dist/.gitkeep", import.meta.url)), "a"));
      },
    },
    // Locales are switched in memory via localeState and persisted per ledger (desktop app, offline).
    paraglideVitePlugin({
      project: "./project.inlang",
      outdir: "./src/lib/paraglide",
      strategy: ["globalVariable", "baseLocale"],
    }),
  ],
});
