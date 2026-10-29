import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// The "Gastos" tab of Relatórios on the mock bindings: bars by tag tree, drill-down, breadcrumb,
// the overlap notice, the register links and the URL state.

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

/**
 * Casa (R$ 150: Mercado 100 and 50 directly on Casa), Lazer (R$ 50) and Viagem (R$ 20), where the
 * hotel carries both Lazer and Viagem, plus R$ 7 without tags: the distinct total is R$ 207 and the
 * bars add up to R$ 227.
 */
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
  await spend(page, "700", "Chiclete");
  await goTo(page, "Relatórios");
  await expect(page.getByTestId("spending")).toBeVisible();
}

const hash = (page: Page) => new URL(page.url()).hash;
const bars = (page: Page) => page.locator('ul[aria-label^="Para onde"], ul[aria-label^="Dentro de"]');
const bar = (page: Page, name: string) => page.getByRole("button", { name: new RegExp(`^${name}:`) });

test("level 0 ranks the trees with Sem tags and the distinct total beside the sum of the bars", async ({ page }) => {
  await setup(page);
  await expect(bars(page).getByRole("button")).toHaveCount(4);
  await expect(bars(page).getByRole("button").first()).toContainText("Casa");
  await expect(bar(page, "Sem tags")).toContainText("7,00");

  // Casa + Lazer + Viagem + Sem tags = 227, but the hotel is in two groups: the real total is 207.
  await expect(page.getByTestId("spending-total")).toContainText("207,00");
  await expect(page.getByTestId("spending-sum")).toContainText("227,00");
  await expect(page.getByTestId("spending-overlap")).toContainText("Um gasto pode estar em mais de um grupo");
});

test("drilling down shows the children and what is direct on the node; the breadcrumb goes back", async ({ page }) => {
  await setup(page);
  await bar(page, "Casa").click();
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?no=\d+$/);
  await expect(page.getByRole("navigation", { name: "Caminho até este grupo" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Dentro de Casa" })).toBeVisible();

  // children + direct = parent
  await expect(bars(page).getByRole("button")).toHaveCount(2);
  await expect(bar(page, "Mercado")).toContainText("100,00");
  await expect(bar(page, "Direto em Casa")).toContainText("50,00");
  await expect(page.getByTestId("spending-total")).toContainText("150,00");
  // One tree below the top: nothing overlaps.
  await expect(page.getByTestId("spending-overlap")).toHaveCount(0);
  await expect(page.getByTestId("spending-sum")).toHaveCount(0);

  // browser back = one level up; the breadcrumb does the same
  await page.goBack();
  await expect(bars(page).getByRole("button")).toHaveCount(4);
  await bar(page, "Casa").click();
  await page.getByRole("navigation", { name: "Caminho até este grupo" }).getByRole("button", { name: "Todas as tags" }).click();
  expect(hash(page)).toBe("#/relatorios");
  await expect(bars(page).getByRole("button")).toHaveCount(4);
});

test("the node survives a filter change and is read back from the address", async ({ page }) => {
  await setup(page);
  await bar(page, "Casa").click();
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?periodo=6-meses&no=\d+$/);
  await expect(page.getByRole("heading", { name: "Dentro de Casa" })).toBeVisible();
  await expect(bar(page, "Mercado")).toContainText("100,00");

  await page.getByLabel("Meses no gráfico").selectOption("24");
  await expect.poll(() => hash(page)).toMatch(/&meses=24$/);
});

test("the trees picker narrows the top and the overlap notice goes away with a single tree", async ({ page }) => {
  await setup(page);
  const trees = page.getByRole("group", { name: "Árvores" });
  await trees.getByRole("button", { name: "Casa", exact: true }).click();
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?arvores=\d+$/);
  await expect(bars(page).getByRole("button")).toHaveCount(1);
  await expect(page.getByTestId("spending-overlap")).toHaveCount(0);
  await expect(page.getByTestId("spending-total")).toContainText("150,00");

  await trees.getByRole("button", { name: "Lazer", exact: true }).click();
  await expect(bars(page).getByRole("button")).toHaveCount(2);
  await expect(page.getByTestId("spending-overlap")).toBeVisible();
  await expect(page.getByTestId("spending-sum")).toContainText("200,00");
  // The hotel is under Lazer and Viagem, but only Lazer and Casa are shown: nothing double counted.
  await expect(page.getByTestId("spending-total")).toContainText("200,00");

  await trees.getByRole("button", { name: "Lazer", exact: true }).click();
  await trees.getByRole("button", { name: "Casa", exact: true }).click();
  expect(hash(page)).toBe("#/relatorios");
  await expect(bars(page).getByRole("button")).toHaveCount(4);
});

test("a bar without subtags opens the register on that tag and period", async ({ page }) => {
  await setup(page);
  await bar(page, "Lazer").click();
  await expect(page).toHaveURL(/#\/contas\/\d+\?tag=\d+&de=\d{4}-\d{2}-01&ate=\d{4}-\d{2}-\d{2}$/);
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();
});

test("inside a node the register link of the node and of a direct row carry the tag", async ({ page }) => {
  await setup(page);
  await bar(page, "Casa").click();
  const link = page.getByRole("link", { name: "Ver lançamentos de Casa" });
  await expect(link).toHaveAttribute("href", /#\/contas\/\d+\?tag=\d+&de=\d{4}-\d{2}-\d{2}&ate=\d{4}-\d{2}-\d{2}$/);
  await bar(page, "Direto em Casa").click();
  await expect(page).toHaveURL(/#\/contas\/\d+\?tag=\d+&de=/);
});

test("Sem tags opens the register on the entries without tags", async ({ page }) => {
  await setup(page);
  await bar(page, "Sem tags").click();
  await expect(page).toHaveURL(/#\/contas\/\d+\?sem-tags=1&de=/);
});

test("bars work from the keyboard and the table view shows the same figures", async ({ page }) => {
  await setup(page);
  await bar(page, "Casa").focus();
  await page.keyboard.press("ArrowDown");
  await expect(bars(page).getByRole("button").nth(1)).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Dentro de Casa" })).toBeVisible();

  await page.getByRole("button", { name: "Ver como tabela" }).first().click();
  const table = page.getByRole("table", { name: "Dentro de Casa" });
  await expect(table.getByRole("row")).toHaveCount(3); // header + Mercado + Direto
  await expect(table).toContainText("Mercado");
  await expect(table).toContainText("100,00");
});

test("a period without spending shows the empty state", async ({ page }) => {
  await setup(page);
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("mes-passado");
  await expect(page.getByText("Nenhum gasto neste período").first()).toBeVisible();
  await expect(bars(page)).toHaveCount(0);
});
