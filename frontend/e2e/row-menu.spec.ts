import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, registerRow, openRegister } from "./helpers";

const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function withRent(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "1000000");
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
  await expect(row.getByRole("button", { name: "Marcar como realizado: Aluguel" })).toBeVisible();
  await expect(row.getByRole("button", { name: "Pular esta: Aluguel" })).toHaveCount(0);
  await expect(trigger(page)).toHaveAttribute("aria-haspopup", "menu");
  await expect(trigger(page)).toHaveAttribute("aria-expanded", "false");

  await trigger(page).click();
  await expect(trigger(page)).toHaveAttribute("aria-expanded", "true");
  const items = page.getByRole("menuitem");
  await expect(items).toHaveText(["Mudar só esta", "Pular esta", "Excluir esta"]);
  // The deletion is last and does not look like the neutral items.
  const color = (name: string) => items.filter({ hasText: name }).evaluate((el) => getComputedStyle(el).color);
  expect(await color("Excluir esta")).not.toBe(await color("Pular esta"));
  await expect(page.getByRole("separator")).toHaveCount(1);
});

test("the keyboard opens the menu, moves between items and Esc returns the focus", async ({ page }) => {
  await withRent(page);
  await trigger(page).focus();
  await page.keyboard.press("Enter");
  const items = page.getByRole("menuitem");
  await expect(items.first()).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(items.nth(1)).toBeFocused();
  await page.keyboard.press("End");
  await expect(items.nth(2)).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(items.first()).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(items.nth(2)).toBeFocused();
  await page.keyboard.press("Home");
  await expect(items.first()).toBeFocused();

  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toHaveCount(0);
  await expect(trigger(page)).toBeFocused();
  await expect(trigger(page)).toHaveAttribute("aria-expanded", "false");

  // Space opens too, and Enter on an item runs it (and the dialog gives the focus back when it closes).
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

test("a press outside closes the menu, and Tab leaves it", async ({ page }) => {
  await withRent(page);
  await trigger(page).click();
  await expect(page.getByRole("menu")).toBeVisible();
  await page.getByRole("heading", { level: 1 }).click();
  await expect(page.getByRole("menu")).toHaveCount(0);

  await trigger(page).click();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("menu")).toHaveCount(0);
});

test("register rows reveal details, edit and the menu on focus and keep deletion in the menu", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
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
