import { expect, test, type Locator, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// UX1-S7: a field has one focus ring (the wrapper's) and the main amount of a dialog is large.

const outlineStyle = (el: Locator) => el.evaluate((n) => getComputedStyle(n).outlineStyle);
const shadow = (el: Locator) => el.evaluate((n) => getComputedStyle(n).boxShadow);
const fontSize = (el: Locator) => el.evaluate((n) => getComputedStyle(n).fontSize);

/** The inner element draws no outline while its .fp-control wrapper shows the ring. */
async function expectSingleRing(input: Locator) {
  await input.focus();
  expect(await outlineStyle(input)).toBe("none");
  const wrapper = input.locator("xpath=ancestor::*[contains(concat(' ', normalize-space(@class), ' '), ' fp-control ')][1]");
  expect(await shadow(wrapper)).not.toBe("none");
}

async function openDialog(page: Page, button: string, name: string) {
  await page.getByRole("button", { name: button }).first().click();
  const dialog = page.getByRole("dialog", { name });
  await expect(dialog).toBeVisible();
  return dialog;
}

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
});

test("Novo lançamento: one ring on the amount and the description, and a large amount", async ({ page }) => {
  const dialog = await openDialog(page, "Novo lançamento", "Novo lançamento");
  const amount = dialog.getByLabel("Quanto");
  await expectSingleRing(amount);
  expect(await fontSize(amount)).toBe("30px");
  await expectSingleRing(dialog.getByLabel("Descrição"));
});

test("Novo agendamento: the value is large and has one ring", async ({ page }) => {
  await goTo(page, "Agendados");
  const dialog = await openDialog(page, "Novo agendamento", "Novo agendamento");
  const amount = dialog.getByLabel("Valor", { exact: true });
  await expectSingleRing(amount);
  expect(await fontSize(amount)).toBe("30px");
});

test("Orçamento: the ceiling is large", async ({ page }) => {
  await page.evaluate(() => (window.location.hash = "/orcamentos?mes=2026-05"));
  const dialog = await openDialog(page, "Novo orçamento", /Novo orçamento/);
  const amount = dialog.getByLabel("Limite do mês");
  await expectSingleRing(amount);
  expect(await fontSize(amount)).toBe("30px");
});

test("Nova conta: the name has one ring and the opening balance stays regular size", async ({ page }) => {
  await goTo(page, "Contas");
  const dialog = await openDialog(page, "Nova conta", "Qual conta vamos cadastrar?");
  await expectSingleRing(dialog.getByLabel("Nome", { exact: true }));
  const balance = dialog.getByLabel(/Quanto tem nela hoje/).first();
  await expectSingleRing(balance);
  expect(await fontSize(balance)).not.toBe("30px");
});
