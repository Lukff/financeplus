import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// The frameless window is resized by the Wails runtime from the mouse events at its edges. A page
// that scrolls puts a scrollbar there, which headless Chromium only draws when asked to.

test.use({ launchOptions: { ignoreDefaultArgs: ["--hide-scrollbars"] }, viewport: { width: 960, height: 600 } });

const sent = (page: Page) => page.evaluate(() => (window as unknown as { sent: string[] }).sent);

/** Presses at a point of the window and moves, the gesture that starts an edge resize. */
async function pull(page: Page, x: number, y: number) {
  await page.mouse.move(x - 40, y - 40);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x - 30, y - 30, { steps: 3 });
  await page.mouse.up();
}

test.beforeEach(async ({ page }) => {
  // What the runtime asks of the shell, which the mock build does not have.
  await page.addInitScript(() => {
    const host = window as unknown as { sent: string[]; chrome: object };
    host.sent = [];
    host.chrome = { ...host.chrome, webview: { postMessage: (message: string) => host.sent.push(message) } };
  });
  await openLedger(page);
  await page.evaluate(() => {
    const host = window as unknown as {
      _wails: { environment?: object; flags?: object; setResizable(value: boolean): void };
    };
    host._wails.environment = { OS: "windows" };
    host._wails.flags ??= {}; // without it the runtime throws before it looks for an edge
    host._wails.setResizable(true);
  });
  await goTo(page, "Configurações");
  await expect
    .poll(
      () =>
        page.evaluate(() => {
          const main = document.querySelector("main")!;
          return main.scrollHeight > main.clientHeight && main.offsetWidth > main.clientWidth;
        }),
      { message: "the page scrolls and shows its scrollbar" },
    )
    .toBe(true);
});

test("the right edge resizes the window while the page scrolls", async ({ page }) => {
  await pull(page, 958, 300);
  expect(await sent(page)).toContain("wails:resize:e-resize");
  expect(await page.evaluate(() => getSelection()!.toString()), "the gesture selects no text").toBe("");
});

test("the bottom-right corner resizes the window while the page scrolls", async ({ page }) => {
  await pull(page, 958, 597);
  expect(await sent(page)).toContain("wails:resize:se-resize");
});

test("maximized, the whole scrollbar is left to the page", async ({ page }) => {
  await page.getByRole("button", { name: "Maximizar" }).click();
  const under = await page.evaluate(() => document.elementFromPoint(958, 300)?.tagName);
  expect(under).toBe("MAIN");
});

test("the corner resizes over the end of the scrollbar too", async ({ page }) => {
  await pull(page, 948, 597); // inside the runtime's corner zone, beyond the edge strip
  expect(await sent(page)).toContain("wails:resize:se-resize");
});

test("the wheel over the edge still scrolls the page", async ({ page }) => {
  await page.mouse.move(958, 300);
  await page.mouse.wheel(0, 200);
  await expect.poll(() => page.evaluate(() => document.querySelector("main")!.scrollTop)).toBeGreaterThan(0);
});
