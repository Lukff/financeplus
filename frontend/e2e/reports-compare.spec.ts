import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// The "Comparar tags" tab of Relatórios on the mock bindings: picking 2 to 8 tags, the URL, the
// figures (series, overlap, distinct total), nested tags and the link from the Gastos overlap notice.

async function newTag(page: Page, name: string, parent?: string) {
  if (parent) await page.getByRole("button", { name: `Adicionar uma subtag em ${parent}` }).click();
  else await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function spend(page: Page, digits: string, description: string, tags: string[] = []) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  const dialog = page.getByRole("dialog");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  if (tags.length) {
    await dialog.getByRole("button", { name: "Tags", exact: true }).click();
    for (const name of tags) await page.getByRole("option", { name, exact: true }).click();
    await page.keyboard.press("Escape");
  }
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog).toBeHidden();
}

/** Casa (Mercado 100 + 50 direct), Lazer 30, hotel 20 in Lazer and Viagem. */
async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Mercado", "Casa");
  await newTag(page, "Lazer");
  await newTag(page, "Viagem");
  await spend(page, "10000", "Feira", ["Mercado"]);
  await spend(page, "5000", "Condomínio", ["Casa"]);
  await spend(page, "3000", "Cinema", ["Lazer"]);
  await spend(page, "2000", "Hotel", ["Lazer", "Viagem"]);
  await goTo(page, "Relatórios");
  await expect(page.getByTestId("spending")).toBeVisible();
}

const hash = (page: Page) => new URL(page.url()).hash;
const picker = (page: Page) => page.getByRole("button", { name: "Tags para comparar" });

async function pick(page: Page, names: string[]) {
  await picker(page).click();
  for (const name of names) await page.getByRole("option", { name, exact: true }).click();
  await page.keyboard.press("Escape");
}

async function openCompare(page: Page) {
  await page.getByRole("tab", { name: "Comparar tags" }).click();
  await expect(page.getByTestId("compare")).toBeVisible();
}

test("asks for at least two tags, then compares them with the overlap and the distinct total", async ({ page }) => {
  await setup(page);
  await openCompare(page);
  await expect(page.getByText("Escolha as tags para comparar")).toBeVisible();
  // The shared tag filter is not offered here: the selection of the tab replaces it.
  await expect(page.getByTestId("report-filters").getByRole("button", { name: "Tags", exact: true })).toHaveCount(0);

  await pick(page, ["Lazer"]);
  await expect(page.getByText("Falta mais uma")).toBeVisible();
  await expect.poll(() => hash(page)).toMatch(/comparar=\d+$/);

  await pick(page, ["Viagem", "Casa"]);
  await expect.poll(() => hash(page)).toMatch(/aba=comparar&comparar=\d+%2C\d+%2C\d+$/);
  const rows = page.getByTestId("compare-row");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(0)).toContainText("Lazer");
  await expect(rows.nth(0)).toContainText("50,00");
  await expect(rows.nth(1)).toContainText("Viagem");
  await expect(rows.nth(1)).toContainText("20,00");
  await expect(rows.nth(2)).toContainText("150,00");

  await expect(page.getByTestId("compare-sum")).toContainText("220,00");
  await expect(page.getByTestId("compare-distinct")).toHaveText("R$ 200,00 no total, sem contar duas vezes");
  await expect(page.getByTestId("compare-overlap-notice")).toBeVisible();
  const pairs = page.getByTestId("compare-pair");
  await expect(pairs).toHaveCount(1);
  await expect(pairs.first()).toContainText("Lazer e Viagem");
  await expect(pairs.first()).toContainText("20,00 em comum");

  // table view of the chart
  await page.getByRole("button", { name: "Ver como tabela" }).click();
  await expect(page.getByRole("table", { name: "Mês a mês, tag por tag" })).toBeVisible();
});

test("removing a tag updates the figures, the address and the minimum", async ({ page }) => {
  await setup(page);
  await openCompare(page);
  await pick(page, ["Lazer", "Viagem"]);
  await expect(page.getByTestId("compare-pair")).toHaveCount(1);

  await page.getByRole("button", { name: "Tirar a tag Viagem" }).click();
  await expect(page.getByText("Falta mais uma")).toBeVisible();
  await expect.poll(() => hash(page)).toMatch(/comparar=\d+$/);
  await expect(page.getByTestId("compare-row")).toHaveCount(0);
});

test("the selection is read back from the address and survives a period change", async ({ page }) => {
  await setup(page);
  await openCompare(page);
  await pick(page, ["Lazer", "Viagem"]);
  const before = hash(page);
  await page.goto(`/${before}`);
  await expect(page.getByTestId("compare-row")).toHaveCount(2);

  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await expect.poll(() => hash(page)).toMatch(/periodo=6-meses/);
  await expect.poll(() => hash(page)).toMatch(/comparar=\d+%2C\d+/);
  await expect(page.getByTestId("compare-row")).toHaveCount(2);
});

test("a tag and its subtag are flagged as nested; disjoint tags have nothing in common", async ({ page }) => {
  await setup(page);
  await openCompare(page);
  await pick(page, ["Casa", "Mercado"]);
  await expect(page.getByTestId("compare-nested")).toContainText("Casa contém Mercado");
  await expect(page.getByTestId("compare-pair").first()).toContainText("100,00 em comum");
  await expect(page.getByTestId("compare-distinct")).toContainText("R$ 150,00 no total");

  await page.getByRole("button", { name: "Tirar a tag Mercado" }).click();
  await pick(page, ["Viagem"]);
  await expect(page.getByTestId("compare-common-none")).toBeVisible();
  await expect(page.getByTestId("compare-nested")).toHaveCount(0);
});

test("a tag total opens the register on that tag and period", async ({ page }) => {
  await setup(page);
  await openCompare(page);
  await pick(page, ["Lazer", "Viagem"]);
  await page.getByTestId("compare-row").first().getByRole("link").click();
  await expect(page).toHaveURL(/#\/contas\/\d+\?tag=\d+&de=\d{4}-\d{2}-\d{2}&ate=\d{4}-\d{2}-\d{2}$/);
});

test("at most 8 tags can be compared", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  const names = ["T1", "T2", "T3", "T4", "T5", "T6", "T7", "T8", "T9"];
  for (const name of names) await newTag(page, name);
  await goTo(page, "Relatórios");
  await openCompare(page);
  await pick(page, names.slice(0, 8));
  await expect(page.getByTestId("compare-pairs").or(page.getByTestId("compare-common-none"))).toBeVisible();
  await picker(page).click();
  await page.getByRole("option", { name: "T9", exact: true }).click();
  await expect(page.getByTestId("tag-picker-notice")).toContainText("no máximo 8 tags");
});

test("the Gastos overlap notice links here with the trees preselected", async ({ page }) => {
  await setup(page);
  await page.getByTestId("spending-compare-link").click();
  await expect(page.getByTestId("compare")).toBeVisible();
  await expect.poll(() => hash(page)).toMatch(/aba=comparar&comparar=\d+%2C\d+%2C\d+$/);
  await expect(page.getByTestId("compare-row")).toHaveCount(3);
  await expect(page.getByTestId("compare-distinct")).toContainText("R$ 200,00 no total");
});
