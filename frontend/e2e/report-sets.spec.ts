import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

async function newTag(page: Page, name: string) {
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** A ledger with one account and two tags, on the Relatórios screen. */
async function openReports(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Lazer");
  await goTo(page, "Relatórios");
  await expect(page.getByRole("heading", { name: "Relatórios", level: 1 })).toBeVisible();
}

const filters = (page: Page) => page.getByTestId("report-filters");
const menu = (page: Page) => page.getByTestId("report-sets");
const tab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true });
const hash = (page: Page) => new URL(page.url()).hash;

async function pickTag(page: Page, name: string) {
  await filters(page).getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name, exact: true }).click();
  await page.keyboard.press("Escape");
}

async function openMenu(page: Page) {
  await menu(page).click();
  await expect(page.getByRole("group", { name: "Filtros salvos desta aba" })).toBeVisible();
}

async function saveCurrent(page: Page, name: string) {
  await openMenu(page);
  await page.getByRole("button", { name: "Salvar filtros atuais…" }).click();
  await page.getByLabel("Nome do filtro salvo").fill(name);
  await page.getByRole("button", { name: "Salvar", exact: true }).click();
}

test("save the current filters, change one by hand, apply the set back", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("este-mes");
  await pickTag(page, "Casa");
  await saveCurrent(page, "Mercado da casa");
  await expect(page.getByRole("dialog")).toBeHidden();

  // The bar shows which set is active, until a filter is changed by hand.
  await expect(menu(page)).toContainText("Em uso: Mercado da casa");
  await filters(page).getByLabel("Período").selectOption("6-meses");
  await expect(menu(page)).not.toContainText("Em uso");
  await expect(menu(page)).toContainText("Filtros salvos");

  await openMenu(page);
  await page.getByRole("button", { name: "Aplicar Mercado da casa" }).click();
  await expect(filters(page).getByLabel("Período")).toHaveValue("este-mes");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?periodo=este-mes&tags=\d+$/);
  await expect(menu(page)).toContainText("Em uso: Mercado da casa");

  // A set is per tab: another tab has none.
  await tab(page, "Patrimônio").click();
  await openMenu(page);
  await expect(page.getByText("Nenhum filtro salvo nesta aba ainda.")).toBeVisible();
});

test("names are unique per tab ignoring case and accents, and rename works", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("3-meses");
  await saveCurrent(page, "Cartão grande");
  await expect(page.getByRole("dialog")).toBeHidden();

  await saveCurrent(page, "CARTAO GRANDE");
  await expect(page.getByRole("dialog")).toContainText("Já existe um filtro salvo com esse nome nesta aba.");
  await page.getByLabel("Nome do filtro salvo").fill("Cartão pequeno");
  await page.getByRole("button", { name: "Salvar", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openMenu(page);
  await page.getByRole("button", { name: "Renomear Cartão grande" }).click();
  await page.getByLabel("Nome do filtro salvo").fill("cartao pequeno");
  await page.getByRole("button", { name: "Renomear", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("Já existe um filtro salvo com esse nome nesta aba.");
  await page.getByLabel("Nome do filtro salvo").fill("Cartão de crédito");
  await page.getByRole("button", { name: "Renomear", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openMenu(page);
  const names = page.getByTestId("report-set").locator(".set-name");
  await expect(names).toHaveText(["Cartão de crédito", "Cartão pequeno"]);
});

test("the default opens with the tab, but never overrides filters already in the address", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("este-mes");
  await pickTag(page, "Lazer");
  await saveCurrent(page, "Lazer do mês");
  await expect(page.getByRole("dialog")).toBeHidden();

  await openMenu(page);
  await page.getByRole("button", { name: "Abrir Lazer do mês por padrão nesta aba" }).click();
  await expect(page.getByTestId("report-set").getByText("Padrão", { exact: true })).toBeVisible();

  // Reopening the tab (leave the screen and come back through the sidebar) applies it.
  await goTo(page, "Tags");
  await goTo(page, "Relatórios");
  await expect(filters(page).getByLabel("Período")).toHaveValue("este-mes");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?periodo=este-mes&tags=\d+$/);
  await expect(menu(page)).toContainText("Em uso: Lazer do mês");

  // An address that already carries filters wins.
  await page.evaluate(() => (location.hash = "#/relatorios?periodo=6-meses"));
  await expect(filters(page).getByLabel("Período")).toHaveValue("6-meses");
  await goTo(page, "Tags");
  await page.evaluate(() => (location.hash = "#/relatorios?periodo=6-meses"));
  await expect(filters(page).getByLabel("Período")).toHaveValue("6-meses");
  await expect(menu(page)).not.toContainText("Em uso");

  // Clearing the default: the tab opens plain again.
  await openMenu(page);
  await page.getByRole("button", { name: "Deixar de abrir Lazer do mês por padrão" }).click();
  await goTo(page, "Tags");
  await goTo(page, "Relatórios");
  await expect(filters(page).getByLabel("Período")).toHaveValue("12-meses");
  expect(hash(page)).toBe("#/relatorios");
});

test("update overwrites a set with the current filters; delete asks first", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("este-mes");
  await pickTag(page, "Casa");
  await saveCurrent(page, "Casa");
  await expect(page.getByRole("dialog")).toBeHidden();

  await filters(page).getByLabel("Período").selectOption("este-ano");
  await openMenu(page);
  await page.getByRole("button", { name: "Atualizar Casa com os filtros atuais" }).click();
  await expect(page.getByRole("dialog")).toContainText("Atualizar “Casa”?");
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(menu(page)).toContainText("Em uso: Casa");

  // The stored set now has the new period: clearing the bar and applying brings it back.
  await page.getByRole("button", { name: "Limpar filtros" }).click();
  await expect(filters(page).getByLabel("Período")).toHaveValue("12-meses");
  await openMenu(page);
  await page.getByRole("button", { name: "Aplicar Casa", exact: true }).click();
  await expect(filters(page).getByLabel("Período")).toHaveValue("este-ano");

  await openMenu(page);
  await page.getByRole("button", { name: "Excluir Casa", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("Excluir o filtro salvo “Casa”?");
  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await openMenu(page);
  await expect(page.getByTestId("report-set")).toHaveCount(1);

  await page.getByRole("button", { name: "Excluir Casa", exact: true }).click();
  await page.getByRole("button", { name: "Excluir", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await openMenu(page);
  await expect(page.getByText("Nenhum filtro salvo nesta aba ainda.")).toBeVisible();
  await expect(menu(page)).not.toContainText("Em uso");
});

test("a custom date range is not saved: the other filters are, and the dialog says so", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("personalizado");
  await pickTag(page, "Casa");
  await openMenu(page);
  await page.getByRole("button", { name: "Salvar filtros atuais…" }).click();
  await expect(page.getByTestId("report-sets-period-note")).toContainText("O período personalizado não é salvo");
  await page.getByLabel("Nome do filtro salvo").fill("Só a tag");
  await page.getByRole("button", { name: "Salvar", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("O período personalizado ficou de fora.")).toBeVisible();

  // Applying it keeps the custom range on screen and restores the tag.
  await filters(page).getByRole("button", { name: "Limpar filtros" }).click();
  await openMenu(page);
  await page.getByRole("button", { name: "Aplicar Só a tag" }).click();
  await expect(filters(page).getByLabel("Período")).toHaveValue("12-meses");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?tags=\d+$/);
});

test("the menu works by keyboard", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("6-meses");
  await menu(page).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("button", { name: "Salvar filtros atuais…" })).toBeVisible();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Nome do filtro salvo")).toBeFocused();
  await page.keyboard.type("Por teclado");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(menu(page)).toContainText("Em uso: Por teclado");
  await menu(page).focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("group", { name: "Filtros salvos desta aba" })).toBeHidden();
});
