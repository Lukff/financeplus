import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { createCard, createChecking, dropFile, goTo, openLedger, openRegister } from "./helpers";

// The app shell fills the window exactly and never scrolls: only <main> does, and only vertically.
// Guards the "page pans out of the screen" bug: visually hidden (.fp-sr, position: absolute) inputs
// anchored to the viewport instead of <main> made the document scrollable once a long review was
// open. Checked at several window sizes and device scale factors, like a scaled Windows display.

const invoice = readFileSync(new URL("../../testdata/importers/mercadopago/card-invoice.pdf", import.meta.url));

const SIZES = [
  { width: 1280, height: 720, scale: 1 },
  { width: 1600, height: 900, scale: 1.25 },
  { width: 1920, height: 1080, scale: 1.5 },
  { width: 960, height: 600, scale: 1 },
  { width: 640, height: 800, scale: 1.5 },
];

/** The document must not scroll at all, <main> must not scroll sideways, and panning does nothing. */
async function expectShellFits(page: Page, where: string) {
  const m = await page.evaluate(() => {
    const d = document.documentElement;
    const main = document.querySelector("main")!;
    window.scrollBy(500, 500);
    const panned = { x: window.scrollX, y: window.scrollY };
    window.scrollTo(0, 0);
    return {
      docX: d.scrollWidth - d.clientWidth,
      docY: d.scrollHeight - d.clientHeight,
      bodyX: document.body.scrollWidth - document.body.clientWidth,
      bodyY: document.body.scrollHeight - document.body.clientHeight,
      mainX: main.scrollWidth - main.clientWidth,
      panned,
      shellH: document.querySelector(".shell")!.getBoundingClientRect().height - d.clientHeight,
    };
  });
  expect(m, where).toEqual({ docX: 0, docY: 0, bodyX: 0, bodyY: 0, mainX: 0, panned: { x: 0, y: 0 }, shellH: 0 });
}

for (const { width, height, scale } of SIZES) {
  test.describe(`${width}x${height} at ${scale}x`, () => {
    test.use({ viewport: { width, height }, deviceScaleFactor: scale });

    test("no screen scrolls the page; the import review keeps its action inside the window", async ({ page }) => {
      await openLedger(page);
      await createChecking(page, "Nubank", "123456789");
      await createCard(page, "Mercado Pago cartão");

      for (const name of ["Início", "Contas", "Favorecidos", "Importar"]) {
        await goTo(page, name);
        await expectShellFits(page, name);
      }

      await dropFile(page, "card-invoice.pdf", invoice);
      await page.getByLabel("Em qual conta entra?").selectOption({ label: "Mercado Pago cartão" });
      await page.getByRole("button", { name: "Revisar lançamentos" }).click();
      await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
      await expectShellFits(page, "Importar: review");

      const action = page.getByRole("button", { name: /^Importar \d+ lançamentos/ });
      await expect(action).toBeVisible();
      const box = (await action.boundingBox())!;
      expect(box.x, "review action: left").toBeGreaterThanOrEqual(0);
      expect(box.x + box.width, "review action: right").toBeLessThanOrEqual(width);
      expect(box.y + box.height, "review action: bottom").toBeLessThanOrEqual(height);

      // Scrolling the review moves <main> only.
      await page.locator("main").evaluate((el) => el.scrollTo(0, el.scrollHeight));
      await expectShellFits(page, "Importar: review scrolled");

      await page.getByRole("tab", { name: "Histórico" }).click();
      await expectShellFits(page, "Importar: Histórico");
      await page.getByRole("tab", { name: "Regras" }).click();
      await expectShellFits(page, "Importar: Regras");

      await openRegister(page, "Nubank");
      await expectShellFits(page, "Register");
    });
  });
}
