import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, registerRow, openRegister } from "./helpers";

const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function withRent(page: Page) {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 1000000 }] });
  await goTo(page, "Agendados");
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Aluguel");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("150000");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

const trigger = (page: Page) => page.getByTestId("due-row").first().getByRole("button", { name: "Mais ações: Aluguel" });

test("a row shows its main action and keeps the rest in a menu", async ({ page }) => {
  await withRent(page);
  const row = page.getByTestId("due-row").first();
  await row.hover();
  await expect(row.getByRole("button", { name: "Marcar como realizado: Aluguel" })).toBeVisible();
  await expect(row.getByRole("button", { name: "Pular esta: Aluguel" })).toHaveCount(0);
  // At rest the actions, text button included, take no room and the amount sits at the row's edge; on
  // hover they appear and the amount moves left (it gives way, it is never covered).
  const actions = () => row.locator(".fp-row-actions").evaluate((el) => el.getBoundingClientRect().width);
  const amountRight = () => row.locator(".fp-amount").evaluate((el) => el.getBoundingClientRect().right);
  await page.mouse.move(0, 0);
  await expect.poll(actions).toBe(0);
  const restRight = await amountRight();
  await row.hover();
  await expect.poll(actions).toBeGreaterThan(0);
  expect(await amountRight()).toBeLessThan(restRight);
  await expect(row.locator(".fp-amount")).toBeVisible();
  // The menu itself (aria, items, deletion last) is tested in Menu.browser.test.ts.
  await trigger(page).click();
  await expect(page.getByRole("menuitem")).toHaveText(["Mudar só esta", "Pular esta", "Excluir esta"]);
});

// Moving between items and Esc are tested in Menu.browser.test.ts; here the item opens a real dialog.
test("Enter on a menu item runs it, and the dialog gives the focus back to the button when it closes", async ({ page }) => {
  await withRent(page);
  await trigger(page).focus();
  await page.keyboard.press("Space");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  const skip = page.getByRole("dialog", { name: "Pular esta ocorrência?" });
  await expect(skip).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(skip).toBeHidden();
  await expect(trigger(page)).toBeFocused();
});

test("a press inside the open menu, even on something that cannot take focus, does not close it", async ({ page }) => {
  await withRent(page);
  await page.getByTestId("due-row").first().hover(); // the "⋯" takes room only on hover or focus
  await trigger(page).click();
  const menu = page.getByRole("menu");
  await expect(page.getByRole("menuitem").first()).toBeFocused();
  const box = (await menu.boundingBox())!;
  // The edge padding of the popup and the separator are not focusable.
  await page.mouse.move(box.x + box.width / 2, box.y + 2);
  await page.mouse.down();
  await expect(menu).toBeVisible();
  await page.mouse.up();
  await expect(menu).toBeVisible();
  const sep = (await page.getByRole("separator").boundingBox())!;
  await page.mouse.click(sep.x + sep.width / 2, sep.y + sep.height / 2);
  await expect(menu).toBeVisible();
  await expect(trigger(page)).toHaveAttribute("aria-expanded", "true");
});

test("register rows reveal details, edit and the menu on focus and keep deletion in the menu", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("500");
  await page.getByLabel("Descrição").fill("Café");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await openRegister(page, "Nubank");

  const row = registerRow(page, "Café");
  const actions = row.locator(".reveal");
  await expect(row.getByRole("button", { name: /^Marcar como compensado/ })).toBeVisible();
  await expect(actions).toHaveCSS("opacity", "0");
  await row.getByRole("button", { name: "Mais ações: Café" }).focus();
  await expect(actions).toHaveCSS("opacity", "1");
  await page.keyboard.press("Enter");
  const del = page.getByRole("menuitem", { name: "Excluir o lançamento Café" });
  await expect(del).toBeVisible();
  const inView = await del.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return r.top >= 0 && r.bottom <= innerHeight && r.left >= 0 && r.right <= innerWidth;
  });
  expect(inView).toBe(true);
});
