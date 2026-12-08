import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, spend } from "./helpers";

// Home dashboard empty states, data cards, Personalizar persistence, and failing card isolation.

const dialog = (page: Page) => page.getByRole("dialog");
const card = (page: Page, name: string) => page.getByTestId(`home-card-${name}`);
const cardOrder = (page: Page) =>
  page
    .getByTestId("home-dashboard")
    .locator('[data-testid^="home-card-"]')
    .evaluateAll((els) => els.map((e) => e.getAttribute("data-testid")!.replace("home-card-", "")));

async function createBudget(page: Page, tag: string, digits: string) {
  await goTo(page, "Orçamentos");
  await page.getByRole("button", { name: "Novo limite" }).first().click();
  await dialog(page)
    .getByRole("button", { name: /Escolher a tag|Tag/ })
    .first()
    .click();
  await page.getByRole("option", { name: tag }).first().click();
  await dialog(page).getByLabel("Limite do mês").fill(digits);
  await dialog(page).getByRole("button", { name: "Criar limite" }).click();
  await expect(dialog(page)).toBeHidden();
}

async function newSchedule(page: Page, name: string, digits: string, day: string) {
  await goTo(page, "Agendados");
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const form = page.getByRole("dialog", { name: "Novo agendamento" });
  await form.getByLabel("Nome", { exact: true }).fill(name);
  await form.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await form.getByLabel("Valor", { exact: true }).fill(digits);
  await form.getByLabel("Dia do mês").fill(day);
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

const ACCOUNTS = [{ name: "Nubank", opening: 100000 }];
const open = (page: Page) => openLedger(page, { accounts: ACCOUNTS });

test("a fresh ledger shows every card with its empty state, and no cash card", async ({ page }) => {
  await open(page);
  await goTo(page, "Início");
  await expect(page.getByTestId("home-dashboard")).toBeVisible();
  await expect.poll(() => cardOrder(page)).toEqual(["spending", "networth", "upcoming"]);

  await expect(card(page, "budget")).toHaveCount(0);
  await expect(card(page, "spending").getByRole("heading", { name: "Nenhum gasto neste mês" })).toBeVisible();
  await expect(card(page, "upcoming").getByRole("heading", { name: "Nada a vencer por enquanto" })).toBeVisible();
  await expect(card(page, "cashflow")).toHaveCount(0);

  await expect(page.getByTestId("net-worth")).toContainText("1.000,00");
  await expect(page.getByTestId("home-scheduled")).toHaveCount(0);
});

/** Every row of cards spans the dashboard, and its cards share one height. */
async function expectFilledRows(page: Page, label: string) {
  const { area, cards } = await page.getByTestId("home-dashboard").evaluate((el) => {
    const box = (e: Element) => {
      const { left, right, top, height } = e.getBoundingClientRect();
      return { left, right, top, height };
    };
    return { area: box(el), cards: [...el.querySelectorAll('[data-testid^="home-card-"]')].map(box) };
  });
  for (const top of new Set(cards.map((c) => c.top))) {
    const row = cards.filter((c) => c.top === top);
    expect(Math.min(...row.map((c) => c.left)), `${label}: row starts at the left`).toBeCloseTo(area.left, 0);
    expect(Math.max(...row.map((c) => c.right)), `${label}: row ends at the right`).toBeCloseTo(area.right, 0);
    expect(new Set(row.map((c) => Math.round(c.height))).size, `${label}: one height per row`).toBe(1);
  }
  return cards;
}

test("no card sits beside an empty column or is stretched past its content", async ({ page }) => {
  await open(page);
  await goTo(page, "Início");
  await expect(card(page, "networth").getByRole("link", { name: "Ver patrimônio" })).toBeVisible();
  await expect(card(page, "upcoming").getByRole("heading", { name: "Nada a vencer por enquanto" })).toBeVisible();
  for (const [width, height] of [
    [960, 600],
    [1440, 900],
  ] as const) {
    await page.setViewportSize({ width, height });
    // Three cards: a pair and one alone on its row.
    const cards = await expectFilledRows(page, `empty at ${width}px`);
    expect(cards).toHaveLength(3);
    // Nothing here comes near the 420 px cap: a card that tall is padding itself.
    for (const c of cards) expect(c.height, `empty at ${width}px`).toBeLessThan(380);
  }
});

/** Two tags with spending and budgets (one within, one over), a rent that sinks the 3-month projection. */
async function seed(page: Page) {
  await openLedger(page, {
    accounts: ACCOUNTS,
    tags: [{ name: "Mercado" }, { name: "Lazer" }],
    entries: [
      { amount: 5000, description: "Feira", tags: ["Mercado"] }, // 50,00
      { amount: 12000, description: "Cinema", tags: ["Lazer"] }, // 120,00
    ],
  });
  await createBudget(page, "Mercado", "10000"); // 50%: within
  await createBudget(page, "Lazer", "10000"); // 120%: over
  await newSchedule(page, "Aluguel", "500000", "28");
  await goTo(page, "Início");
}

test("the dashboard fits the window at the common widths (the app's minimum is 960px), in light and dark", async ({
  page,
}) => {
  await seed(page);
  // The minimum window in light and a large one in dark bracket the sizes and themes in between.
  for (const [scheme, width] of [
    ["light", 960],
    ["dark", 1440],
  ] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.setViewportSize({ width, height: 900 });
    await expect(page.getByTestId("home-card-cashflow")).toBeVisible();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow, `${scheme} at ${width}px`).toBeLessThanOrEqual(0);
    for (const name of ["spending", "networth", "upcoming", "cashflow"]) {
      const box = await card(page, name).boundingBox();
      expect(box!.x + box!.width, `${name} at ${width}px (${scheme})`).toBeLessThanOrEqual(width + 0.5);
    }
    await expectFilledRows(page, `${scheme} at ${width}px`);
  }
});

test("budget, spending, next bills and the cash warning follow the data", async ({ page }) => {
  await seed(page);

  // One card: the total, the summary, the tags with a limit first (over before within), then the rest.
  const spending = card(page, "spending");
  await expect(spending.getByTestId("home-spending-summary")).toContainText("170,00");
  await expect(spending.getByTestId("home-spending-summary")).toContainText("1 limite estourado");
  const rows = spending.getByTestId("home-spend-row");
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toHaveAttribute("data-state", "over");
  await expect(rows.first()).toContainText("Lazer");
  await expect(rows.first()).toContainText("R$ 20,00 acima");
  await expect(rows.nth(1)).toHaveAttribute("data-state", "within");
  await expect(rows.nth(1)).toContainText("de R$ 100,00");
  await expect(spending.getByRole("link", { name: "Ver gastos" })).toHaveAttribute(
    "href",
    /#\/relatorios\?.*periodo=este-mes/,
  );

  await expect(card(page, "networth")).toBeVisible();
  await expect(card(page, "networth").getByRole("link", { name: "Ver patrimônio" })).toHaveAttribute(
    "href",
    /aba=patrimonio/,
  );

  const upcoming = card(page, "upcoming");
  await expect(upcoming.getByTestId("home-upcoming-row").first()).toContainText("Aluguel");
  await expect(upcoming.getByTestId("home-upcoming-row").first()).toContainText("5.000,00");

  await expect(card(page, "cashflow").getByTestId("home-cash-warning")).toContainText("fica abaixo de zero");
  await expect(card(page, "cashflow").getByRole("link", { name: "Ver a projeção de caixa" })).toHaveAttribute(
    "href",
    /aba=caixa/,
  );

  await spend(page, "4000", "Feira 2", "Mercado"); // 90,00 total: near
  await expect(spending.getByTestId("home-spending-summary")).toContainText("1 perto");
  await expect(rows.nth(1)).toHaveAttribute("data-state", "near");
});

test("Personalizar hides a tree without a budget from the spending card and keeps it after a reload", async ({
  page,
}) => {
  await openLedger(page, {
    accounts: ACCOUNTS,
    tags: [{ name: "Mercado" }, { name: "Quem" }],
    entries: [
      { amount: 5000, description: "Feira", tags: ["Mercado"] },
      { amount: 8500, description: "Mesada", tags: ["Quem"] },
    ],
  });
  await createBudget(page, "Mercado", "10000");
  await goTo(page, "Início");
  const spending = card(page, "spending");
  await expect(spending.getByTestId("home-spend-row").filter({ hasText: "Quem" })).toBeVisible();

  await page.getByRole("button", { name: "Personalizar" }).click();
  const customize = page.getByRole("dialog", { name: "Personalizar o início" });
  await expect(customize.getByText("Árvores sem orçamento em Gastos do mês")).toBeVisible();
  await expect(customize.getByRole("switch", { name: "Mostrar Mercado" })).toHaveCount(0);
  await customize.getByRole("switch", { name: "Mostrar Quem" }).uncheck();
  await customize.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(spending.getByTestId("home-spend-row").filter({ hasText: "Quem" })).toHaveCount(0);
  await expect(spending.getByTestId("home-spend-row").filter({ hasText: "Mercado" })).toBeVisible();

  await page.reload();
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await goTo(page, "Início");
  await expect(card(page, "spending").getByTestId("home-spend-row").filter({ hasText: "Mercado" })).toBeVisible();
  await expect(card(page, "spending").getByTestId("home-spend-row").filter({ hasText: "Quem" })).toHaveCount(0);
  await page.getByRole("button", { name: "Personalizar" }).click();
  await expect(page.getByRole("switch", { name: "Mostrar Quem" })).not.toBeChecked();
});

test("Personalizar toggles and reorders the cards, with the keyboard, and keeps the choice after a reload", async ({
  page,
}) => {
  await open(page);
  await goTo(page, "Início");
  await expect.poll(() => cardOrder(page)).toEqual(["spending", "networth", "upcoming"]);

  await page.getByRole("button", { name: "Personalizar" }).click();
  const customize = page.getByRole("dialog", { name: "Personalizar o início" });
  await expect(customize).toBeVisible();
  // The first card cannot go up and the last cannot go down.
  await expect(customize.getByRole("button", { name: "Subir o card Gastos do mês" })).toBeDisabled();
  await expect(customize.getByRole("button", { name: "Descer o card Caixa" })).toBeDisabled();

  await customize.getByRole("checkbox", { name: "Mostrar o card Patrimônio" }).uncheck();
  // Reorder with the keyboard only: focus the button and press Enter.
  const down = customize.getByRole("button", { name: "Descer o card Gastos do mês" });
  await down.focus();
  await page.keyboard.press("Enter"); // past the hidden Patrimônio, below Próximas contas
  await expect(customize.getByRole("button", { name: "Descer o card Gastos do mês" })).toBeFocused();
  await customize.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog(page)).toBeHidden();

  await expect.poll(() => cardOrder(page)).toEqual(["upcoming", "spending"]);
  await expect(card(page, "networth")).toHaveCount(0);

  // The mock keeps the layout per ledger across a reload, the way the ledger file does.
  await page.reload();
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await goTo(page, "Início");
  await expect.poll(() => cardOrder(page)).toEqual(["upcoming", "spending"]);

  // Back to the default.
  await page.getByRole("button", { name: "Personalizar" }).click();
  await page.getByRole("button", { name: "Voltar ao padrão" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Salvar" }).click();
  await expect.poll(() => cardOrder(page)).toEqual(["spending", "networth", "upcoming"]);
});

test("turning every card off leaves the summary and says so in the dialog", async ({ page }) => {
  await open(page);
  await goTo(page, "Início");
  await page.getByRole("button", { name: "Personalizar" }).click();
  const customize = page.getByRole("dialog", { name: "Personalizar o início" });
  for (const name of ["Gastos do mês", "Patrimônio", "Próximas contas", "Caixa"]) {
    await customize.getByRole("checkbox", { name: `Mostrar o card ${name}` }).uncheck();
  }
  await expect(customize.getByTestId("home-customize-none")).toBeVisible();
  await customize.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect.poll(() => cardOrder(page)).toEqual([]);
  await expect(page.getByTestId("net-worth")).toBeVisible();
  await expect(page.getByRole("button", { name: "Personalizar" })).toBeVisible();
});

test("a failing card shows its error inline and the others keep working", async ({ page }) => {
  await open(page);
  await goTo(page, "Contas");
  await page.evaluate(() => ((window as unknown as { __mockHomeFail: string[] }).__mockHomeFail = ["Upcoming"]));
  await goTo(page, "Início");
  const upcoming = card(page, "upcoming");
  await expect(upcoming.getByRole("alert")).toContainText("Não foi possível carregar este card");
  await expect(card(page, "spending").getByRole("heading", { name: "Nenhum gasto neste mês" })).toBeVisible();
  await expect(card(page, "networth")).toBeVisible();
  await expect(page.getByTestId("net-worth")).toBeVisible();
});
