import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

/**
 * Casa (R$ 150: Mercado 100 and 50 directly on Casa), Lazer (R$ 50) and Viagem (R$ 20), where the
 * hotel carries both Lazer and Viagem, plus R$ 7 without tags: the distinct total is R$ 207 and the
 * bars add up to R$ 227.
 */
async function setup(page: Page) {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Casa" }, { name: "Mercado", parent: "Casa" }, { name: "Lazer" }, { name: "Viagem" }],
    entries: [
      { amount: 10000, description: "Feira", tags: ["Mercado"] },
      { amount: 5000, description: "Condomínio", tags: ["Casa"] },
      { amount: 3000, description: "Cinema", tags: ["Lazer"] },
      { amount: 2000, description: "Hotel", tags: ["Lazer", "Viagem"] },
      { amount: 700, description: "Chiclete" },
    ],
  });
  await goTo(page, "Relatórios");
  await expect(page.getByTestId("spending")).toBeVisible();
}

const hash = (page: Page) => new URL(page.url()).hash;
const bars = (page: Page) => page.locator('ul[aria-label^="Para onde"], ul[aria-label^="Dentro de"]');
const bar = (page: Page, name: string) => page.getByRole("button", { name: new RegExp(`^${name}:`) });

test("level 0 ranks the trees with Sem tags and the distinct total beside the sum of the bars; a period without spending shows the empty state", async ({
  page,
}) => {
  await setup(page);
  await expect(bars(page).getByRole("button")).toHaveCount(4);
  await expect(bars(page).getByRole("button").first()).toContainText("Casa");
  await expect(bar(page, "Sem tags")).toContainText("7,00");

  await expect(page.getByTestId("spending-total")).toContainText("207,00");
  await expect(page.getByTestId("spending-sum")).toContainText("227,00");
  await expect(page.getByTestId("spending-overlap")).toContainText("Um gasto pode estar em mais de um grupo");

  await page.getByTestId("report-filters").getByLabel("Período").selectOption("mes-passado");
  await expect(page.getByText("Nenhum gasto neste período").first()).toBeVisible();
  await expect(bars(page)).toHaveCount(0);
});

test("drilling down shows the children and what is direct on the node; the breadcrumb goes back", async ({ page }) => {
  await setup(page);
  await bar(page, "Casa").click();
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?no=\d+$/);
  await expect(page.getByRole("navigation", { name: "Caminho até este grupo" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Dentro de Casa" })).toBeVisible();

  await expect(bars(page).getByRole("button")).toHaveCount(2);
  await expect(bar(page, "Mercado")).toContainText("100,00");
  await expect(bar(page, "Direto em Casa")).toContainText("50,00");
  await expect(page.getByTestId("spending-total")).toContainText("150,00");
  // One tree below top level: no overlap.
  await expect(page.getByTestId("spending-overlap")).toHaveCount(0);
  await expect(page.getByTestId("spending-sum")).toHaveCount(0);

  await page.goBack();
  await expect(bars(page).getByRole("button")).toHaveCount(4);
  await bar(page, "Casa").click();
  await page
    .getByRole("navigation", { name: "Caminho até este grupo" })
    .getByRole("button", { name: "Todas as tags" })
    .click();
  await expect.poll(() => hash(page)).toBe("#/relatorios");
  await expect(bars(page).getByRole("button")).toHaveCount(4);
});

test("the trees picker narrows the top and the overlap notice goes away with a single tree; the node survives a filter change and is read back from the address", async ({
  page,
}) => {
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
  // Hotel belongs to Lazer and Viagem, but only Lazer and Casa are selected.
  await expect(page.getByTestId("spending-total")).toContainText("200,00");

  await trees.getByRole("button", { name: "Lazer", exact: true }).click();
  await trees.getByRole("button", { name: "Casa", exact: true }).click();
  await expect.poll(() => hash(page)).toBe("#/relatorios");
  await expect(bars(page).getByRole("button")).toHaveCount(4);

  await bar(page, "Casa").click();
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?periodo=6-meses&no=\d+$/);
  await expect(page.getByRole("heading", { name: "Dentro de Casa" })).toBeVisible();
  await expect(bar(page, "Mercado")).toContainText("100,00");

  await page.getByLabel("Meses no gráfico").selectOption("24");
  await expect.poll(() => hash(page)).toMatch(/&meses=24$/);
});

test("the register links: a tag without subtags opens as itself, a node and its direct row, and Sem tags carry the tag and the period", async ({
  page,
}) => {
  await setup(page);
  // A tag without subtags opens like the others (its own chart); its row and button lead to the register.
  await bar(page, "Lazer").click();
  await expect(page.getByRole("heading", { name: "Dentro de Lazer" })).toBeVisible();
  await expect(bar(page, "Lazer")).toBeVisible(); // named after the tag, not "Direto em Lazer"
  await bar(page, "Lazer").click();
  await expect(page).toHaveURL(/#\/lancamentos\?tag=\d+&de=\d{4}-\d{2}-01&ate=\d{4}-\d{2}-\d{2}$/);
  await expect(page.getByRole("heading", { name: "Todos os lançamentos" })).toBeVisible();

  // Inside a node the register link of the node and of a direct row carry the tag.
  await goTo(page, "Relatórios");
  await bar(page, "Casa").click();
  const link = page.getByRole("link", { name: "Ver lançamentos de Casa" });
  await expect(link).toHaveAttribute("href", /#\/lancamentos\?tag=\d+&de=\d{4}-\d{2}-\d{2}&ate=\d{4}-\d{2}-\d{2}$/);
  await bar(page, "Direto em Casa").click();
  await expect(page).toHaveURL(/#\/lancamentos\?tag=\d+&de=/);

  // Sem tags opens the register on the entries without tags.
  await goTo(page, "Relatórios");
  await expect(bar(page, "Sem tags")).toBeVisible();
  await bar(page, "Sem tags").click();
  await expect(page).toHaveURL(/#\/lancamentos\?sem-tags=1&de=/);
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

test("one-month periods show each tag's limit on its row; the switch and longer periods hide them", async ({
  page,
}) => {
  await setup(page);
  for (const [tag, digits] of [
    [/^Casa/, "10000"],
    ["Mercado", "8000"],
  ] as const) {
    await page.evaluate(() => (window.location.hash = "/orcamentos"));
    await page.getByRole("button", { name: "Novo limite" }).first().click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: /Escolher a tag|Tag/ })
      .first()
      .click();
    await page.getByRole("option", { name: tag }).first().click();
    await page.getByRole("dialog").getByLabel("Limite do mês").fill(digits);
    await page.getByRole("dialog").getByRole("button", { name: "Criar limite" }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
  }
  await goTo(page, "Relatórios");
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("este-mes");

  await expect(bar(page, "Casa")).toHaveAccessibleName(/R\$\s50,00 acima do limite/);
  await expect(bars(page).getByText(/R\$\s50,00 acima/)).toBeVisible();
  // The subtag with its own limit shows inside its parent.
  await expect(bars(page).getByRole("group", { name: /^Mercado:.*R\$\s20,00 acima/ })).toBeVisible();
  // A tag without a limit offers to define one, which opens the limit dialog with the tag chosen.
  await bar(page, "Lazer").hover();
  await page.getByRole("button", { name: "Definir limite para Lazer" }).click();
  await expect(page.getByRole("dialog")).toContainText("Lazer");
  await page.keyboard.press("Escape");

  await page.getByTestId("spending-limits-switch").getByRole("switch").uncheck();
  await expect(page).toHaveURL(/limites=0/);
  await expect(bars(page).getByText(/acima/)).toHaveCount(0);
  await page.getByTestId("spending-limits-switch").getByRole("switch").check();

  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await expect(page.getByTestId("spending-limits-switch")).toContainText("nas linhas, só em período de um mês");
  await expect(page.getByTestId("spending-limits-switch").getByRole("switch")).toBeChecked();
  await expect(bars(page).getByText(/acima/)).toHaveCount(0);
});

test("Mês a mês of one tag draws each month's limit and counts the months over it", async ({ page }) => {
  await setup(page);
  await page.evaluate(() => (window.location.hash = "/orcamentos"));
  await page.getByRole("button", { name: "Novo limite" }).first().click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: /Escolher a tag|Tag/ })
    .first()
    .click();
  await page.getByRole("option", { name: /^Casa/ }).first().click();
  await page.getByRole("dialog").getByLabel("Limite do mês").fill("10000");
  await page.getByRole("dialog").getByRole("button", { name: "Criar limite" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await goTo(page, "Relatórios");
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await expect(page.getByTestId("limit-line")).toHaveCount(0);
  await bar(page, "Casa").click();
  await expect(page.getByTestId("limit-line")).toBeVisible();
  await expect(page.getByTestId("limit-over")).toHaveCount(1); // only this month (R$ 150 of R$ 100)
  // Same scale as the columns (plot is in reais, limits in centavos).
  const geometry = await page.locator('[data-testid="limit-line"]').evaluate((svg) => {
    const line = svg.querySelector("path")!.getBoundingClientRect();
    const bars = Array.from(svg.parentElement!.querySelectorAll(".lc-bar")).map((el) => el.getBoundingClientRect());
    // Stacked columns consist of several bar segments.
    return {
      lineY: line.top,
      barTop: Math.min(...bars.map((r) => r.top)),
      barBottom: Math.max(...bars.map((r) => r.bottom)),
    };
  });
  expect(geometry.lineY).toBeGreaterThan(geometry.barTop);
  expect(geometry.lineY).toBeLessThan(geometry.barBottom);
  await expect(page.getByTestId("spending-limit-note")).toContainText(/Passou do limite em 1 de 6 meses/);

  await page.getByRole("button", { name: "Ver como tabela" }).nth(1).click();
  const table = page.getByRole("table", { name: /Casa/ }).last();
  await expect(table.getByRole("columnheader", { name: "Limite" })).toBeVisible();
  await expect(table).toContainText("100,00");
});

test("a subtag's limit line: opening it from the list or filtering by it alone", async ({ page }) => {
  await setup(page);
  await page.evaluate(() => (window.location.hash = "/orcamentos"));
  await page.getByRole("button", { name: "Novo limite" }).first().click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: /Escolher a tag|Tag/ })
    .first()
    .click();
  await page.getByRole("option", { name: "Mercado" }).first().click();
  await page.getByRole("dialog").getByLabel("Limite do mês").fill("8000");
  await page.getByRole("dialog").getByRole("button", { name: "Criar limite" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await goTo(page, "Relatórios");
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  await bar(page, "Casa").click();
  await bar(page, "Mercado").click();
  await expect(page.getByRole("heading", { name: "Dentro de Mercado" })).toBeVisible();
  await expect(page.getByTestId("limit-line")).toBeVisible();
  await expect(page.getByTestId("spending-limit-note")).toContainText(/Passou do limite em 1 de 6 meses/);

  // The same through the tag filter: the chart shows only Mercado, so the stack and the line compare the same amount.
  await goTo(page, "Relatórios");
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("6-meses");
  const tagsField = page
    .getByTestId("report-filters")
    .getByRole("button", { name: /Adicionar|Tags/ })
    .first();
  await tagsField.click();
  await page
    .getByRole("option", { name: /Mercado/ })
    .first()
    .click();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("limit-line")).toBeVisible();
  await expect(page.getByTestId("spending-limit-note")).toContainText(/Passou do limite em 1 de 6 meses/);
});

test("a limit over some accounts is announced, and 'Ver só essas contas' narrows the report so it applies", async ({
  page,
}) => {
  await setup(page);
  // Lazer (R$ 50 this month, all on Nubank) has a R$ 40 limit only on Nubank.
  await page.evaluate(() => (window.location.hash = "/orcamentos"));
  await page.getByRole("button", { name: "Novo limite" }).first().click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: /Escolher a tag|Tag/ })
    .first()
    .click();
  await page.getByRole("option", { name: "Lazer" }).first().click();
  await page.getByRole("dialog").getByLabel("Limite do mês").fill("4000");
  await page.getByRole("dialog").getByLabel("Nubank").check();
  await page.getByRole("dialog").getByRole("button", { name: "Criar limite" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  // One month, every account: the row says where the limit is instead of showing it.
  await goTo(page, "Relatórios");
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("este-mes");
  const note = page.getByTestId("spending-limit-elsewhere");
  await expect(note).toContainText(/Limite de R\$\s40,00 só em Nubank/);
  await expect(bar(page, "Lazer")).not.toHaveAccessibleName(/limite/);
  await note.getByRole("button", { name: "Ver só essas contas" }).click();
  await expect(page).toHaveURL(/contas=\d+/);
  await expect(bar(page, "Lazer")).toHaveAccessibleName(/R\$\s10,00 acima do limite/);
  await expect(page.getByTestId("spending-limit-elsewhere")).toHaveCount(0);

  // The chart of the tag, over every account: the same notice, and the button brings the line.
  await page.evaluate(() => (window.location.hash = "/relatorios?periodo=6-meses"));
  await bar(page, "Lazer").click();
  await expect(page.getByTestId("limit-line")).toHaveCount(0);
  const lineNote = page.getByTestId("spending-line-elsewhere");
  await expect(lineNote).toContainText(/Lazer tem limite de R\$\s40,00 só em Nubank/);
  await lineNote.getByRole("button", { name: "Ver só essas contas" }).click();
  await expect(page.getByTestId("limit-line")).toBeVisible();
  await expect(page.getByTestId("spending-limit-note")).toContainText(/Passou do limite em 1 de 6 meses/);
});

test("pointing at or focusing a bar says what the others share with it, and the click still opens the tag", async ({
  page,
}) => {
  await setup(page);
  await bar(page, "Viagem").hover();
  await expect(bar(page, "Lazer")).toContainText(/20,00 de R\$\s50,00/);
  await expect(bar(page, "Casa")).not.toContainText(" de R$");
  await expect(bar(page, "Viagem")).toHaveAccessibleDescription(/^Também em: Lazer R\$\s20,00$/);

  await page.mouse.move(0, 0);
  await expect(bar(page, "Lazer")).not.toContainText(" de R$");

  await bar(page, "Viagem").hover();
  await bar(page, "Lazer").focus();
  await expect(bar(page, "Viagem")).toContainText(/20,00 de R\$\s20,00/);
  await bar(page, "Lazer").press("Enter");
  await expect(page.getByRole("heading", { name: "Dentro de Lazer" })).toBeVisible();
});
