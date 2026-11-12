import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// The "Comparar tags" tab of Relatórios on the mock bindings: picking 2 to 8 tags, the URL, the
// figures (series, overlap, distinct total), nested tags and the link from the Gastos overlap notice.

const NAMES = ["T1", "T2", "T3", "T4", "T5", "T6", "T7", "T8", "T9"];

/**
 * Casa (Mercado 100 + 50 direct), Lazer 30, hotel 20 in Lazer and Viagem. `extraTags` adds nine empty tags
 * (T1 to T9) for the limit of eight.
 */
async function setup(page: Page, extraTags = false) {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Casa" }, { name: "Mercado", parent: "Casa" }, { name: "Lazer" }, { name: "Viagem" }, ...(extraTags ? NAMES.map((name) => ({ name })) : [])],
    entries: [
      { amount: 10000, description: "Feira", tags: ["Mercado"] },
      { amount: 5000, description: "Condomínio", tags: ["Casa"] },
      { amount: 3000, description: "Cinema", tags: ["Lazer"] },
      { amount: 2000, description: "Hotel", tags: ["Lazer", "Viagem"] },
    ],
  });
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

test("asks for at least two tags, compares them with the overlap and the distinct total, updates on removal, reads the selection back from the address and links to the register", async ({ page }) => {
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

  // Removing a tag updates the figures, the address and the minimum.
  await page.getByRole("button", { name: "Tirar a tag Casa" }).click();
  await expect(pairs).toHaveCount(1);
  await page.getByRole("button", { name: "Tirar a tag Viagem" }).click();
  await expect(page.getByText("Falta mais uma")).toBeVisible();
  await expect.poll(() => hash(page)).toMatch(/comparar=\d+$/);
  await expect(rows).toHaveCount(0);

  // The selection is read back from the address and survives a period change.
  await pick(page, ["Viagem"]);
  const before = hash(page);
  await page.goto(`/${before}`);
  await expect(rows).toHaveCount(2);
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await expect.poll(() => hash(page)).toMatch(/periodo=6-meses/);
  await expect.poll(() => hash(page)).toMatch(/comparar=\d+%2C\d+/);
  await expect(rows).toHaveCount(2);

  // A tag total opens the register on that tag and period.
  await rows.first().getByRole("link").click();
  await expect(page).toHaveURL(/#\/contas\/\d+\?tag=\d+&de=\d{4}-\d{2}-\d{2}&ate=\d{4}-\d{2}-\d{2}$/);
});

test("a tag and its subtag are flagged as nested; disjoint tags have nothing in common; at most 8 tags can be compared", async ({ page }) => {
  await setup(page, true);
  await openCompare(page);
  await pick(page, ["Casa", "Mercado"]);
  await expect(page.getByTestId("compare-nested")).toContainText("Casa contém Mercado");
  await expect(page.getByTestId("compare-pair").first()).toContainText("100,00 em comum");
  await expect(page.getByTestId("compare-distinct")).toContainText("R$ 150,00 no total");

  await page.getByRole("button", { name: "Tirar a tag Mercado" }).click();
  await pick(page, ["Viagem"]);
  await expect(page.getByTestId("compare-common-none")).toBeVisible();
  await expect(page.getByTestId("compare-nested")).toHaveCount(0);

  // The limit: eight tags, the ninth is refused with a notice.
  await page.getByRole("button", { name: "Tirar a tag Casa" }).click();
  await page.getByRole("button", { name: "Tirar a tag Viagem" }).click();
  await pick(page, NAMES.slice(0, 8));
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
