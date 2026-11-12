import { expect, test, type Page } from "@playwright/test";
import { accountRow, createCard, createChecking, goTo, openLedger, openRegister, clickRowAction } from "./helpers";

// A lightweight guard against layout regressions: the main screens at a few window widths never
// scroll the page sideways, and the controls that matter stay on screen. One page, one browser.

const WIDTHS = [640, 1024, 1440];

async function spend(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** The page must not scroll horizontally (inner scrollers are fine). */
async function expectNoPageOverflow(page: Page, where: string) {
  const overflow = await page.evaluate(() => {
    const el = document.scrollingElement!;
    const main = document.querySelector("main");
    return { page: el.scrollWidth - el.clientWidth, main: main ? main.scrollWidth - main.clientWidth : 0 };
  });
  expect(overflow, where).toEqual({ page: 0, main: 0 });
}

async function expectInViewport(page: Page, locator: ReturnType<Page["locator"]>, where: string) {
  await expect(locator, where).toBeVisible();
  const box = (await locator.boundingBox())!;
  const view = page.viewportSize()!;
  expect(box.x, `${where}: left`).toBeGreaterThanOrEqual(0);
  expect(box.y, `${where}: top`).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width, `${where}: right`).toBeLessThanOrEqual(view.width);
  expect(box.y + box.height, `${where}: bottom`).toBeLessThanOrEqual(view.height);
}

test("main screens fit the window at narrow, default and wide sizes", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  await openLedger(page);
  await createChecking(page, "Nubank", "123456789");
  await spend(page, "5000", "Almoço com um nome de descrição bem comprido para forçar o corte do texto");
  await spend(page, "123456789", "Compra grande");

  for (const width of WIDTHS) {
    await page.setViewportSize({ width, height: 800 });

    for (const screen of ["Início", "Contas", "Organizar", "Planejar", "Configurações", "Importar"]) {
      await goTo(page, screen);
      await expect(page.getByRole("heading", { level: 1, name: screen === "Importar" ? "Importar extrato" : screen })).toBeVisible();
      await expectNoPageOverflow(page, `${screen} at ${width}px`);
    }

    await openRegister(page, "Nubank");
    await expectNoPageOverflow(page, `register at ${width}px`);
    await expectInViewport(page, page.getByRole("button", { name: "Novo lançamento" }).last(), `new entry button at ${width}px`);
    // From the minimum window width up, the row actions stay reachable without scrolling the list sideways.
    if (width >= 1024) {
      await expectInViewport(page, page.getByRole("button", { name: /^Mais ações: Compra grande/ }), `row actions at ${width}px`);
    }
  }
});

test("dialogs keep their buttons on screen in a short window", async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 500 });
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");

  await page.keyboard.press("g");
  const entry = page.getByRole("dialog", { name: "Novo lançamento" });
  await expectInViewport(page, entry.getByRole("button", { name: /^Salvar/ }), "quick entry save button");
  await page.keyboard.press("Escape");
  await expect(entry).toBeHidden();

  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await expectInViewport(page, dialog.getByRole("button", { name: "Criar conta" }), "new account confirm button");
});

test("at 1440x900 a card row keeps name, 'a pagar' and amount on one line", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openLedger(page);
  await createCard(page, "Visa");
  await goTo(page, "Contas");
  await clickRowAction(accountRow(page, "Visa").getByRole("button", { name: "Mais ações: Visa", exact: true }));
  await page.getByRole("menuitem", { name: "Ajustar saldo inicial" }).click();
  const dialog = page.getByRole("dialog", { name: "Saldo inicial de “Visa”" });
  await dialog.getByLabel("Quanto você devia nela?").fill("80000");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  const row = accountRow(page, "Visa");
  await expect(row.locator(".note")).toHaveText("a pagar");
  const mid = async (loc: ReturnType<typeof row.locator>) => {
    const b = (await loc.boundingBox())!;
    return b.y + b.height / 2;
  };
  const name = await mid(row.getByRole("link", { name: /^Abrir/ }));
  expect(Math.abs((await mid(row.locator(".note"))) - name)).toBeLessThan(4);
  expect(Math.abs((await mid(row.locator(".amount"))) - name)).toBeLessThan(4);
  expect((await row.boundingBox())!.height).toBeLessThan(50);
});
