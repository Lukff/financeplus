import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// The Home dashboard (M5-S9) on the mock bindings: the cards with their empty states, data from
// budgets, spending, schedules and the cash projection, the "Personalizar" dialog (toggle, reorder
// with the keyboard, persisted across a reload) and a failing card that does not hide the others.

const dialog = (page: Page) => page.getByRole("dialog");
const card = (page: Page, name: string) => page.getByTestId(`home-card-${name}`);
const cardOrder = (page: Page) =>
  page.getByTestId("home-dashboard").locator('[data-testid^="home-card-"]').evaluateAll((els) => els.map((e) => e.getAttribute("data-testid")!.replace("home-card-", "")));

async function newTag(page: Page, name: string) {
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(dialog(page)).toBeHidden();
}

async function spend(page: Page, digits: string, description: string, tag: string) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await dialog(page).getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name: tag, exact: true }).click();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog(page)).toBeHidden();
}

async function createBudget(page: Page, tag: string, digits: string) {
  await goTo(page, "Orçamentos");
  await page.getByRole("button", { name: "Novo orçamento" }).first().click();
  await dialog(page).getByRole("button", { name: /Escolher a tag|Tag/ }).first().click();
  await page.getByRole("option", { name: tag }).first().click();
  await dialog(page).getByLabel("Limite do mês").fill(digits);
  await dialog(page).getByRole("button", { name: "Criar orçamento" }).click();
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

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
});

test("a fresh ledger shows every card with its empty state, and no cash card", async ({ page }) => {
  await goTo(page, "Início");
  await expect(page.getByTestId("home-dashboard")).toBeVisible();
  await expect.poll(() => cardOrder(page)).toEqual(["budget", "spending", "networth", "upcoming"]);

  await expect(card(page, "budget").getByRole("heading", { name: "Nenhum orçamento neste mês" })).toBeVisible();
  await expect(card(page, "spending").getByRole("heading", { name: "Nenhum gasto neste mês" })).toBeVisible();
  await expect(card(page, "upcoming").getByRole("heading", { name: "Nada a vencer por enquanto" })).toBeVisible();
  await expect(card(page, "cashflow")).toHaveCount(0);

  // The existing blocks are still there.
  await expect(page.getByTestId("net-worth")).toContainText("1.000,00");
  await expect(page.getByTestId("untagged-card")).toBeVisible();
  await expect(page.getByTestId("home-scheduled")).toHaveCount(0); // merged into "Próximas contas"

  await card(page, "budget").getByRole("button", { name: "Criar o primeiro orçamento" }).click();
  await expect(page).toHaveURL(/#\/planejar\?aba=orcamento/);
});

/** Two tags with spending and budgets (one within, one over), a rent that sinks the 3-month projection. */
async function seed(page: Page) {
  await goTo(page, "Tags");
  await newTag(page, "Mercado");
  await newTag(page, "Lazer");
  await spend(page, "5000", "Feira", "Mercado"); // 50,00
  await spend(page, "12000", "Cinema", "Lazer"); // 120,00
  await createBudget(page, "Mercado", "10000"); // 50%: within
  await createBudget(page, "Lazer", "10000"); // 120%: over
  await newSchedule(page, "Aluguel", "500000", "28");
  await goTo(page, "Início");
}

test("the dashboard fits the window at the common widths (the app's minimum is 960px), in light and dark", async ({ page }) => {
  await seed(page);
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    for (const width of [640, 960, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expect(page.getByTestId("home-card-cashflow")).toBeVisible();
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(overflow, `${scheme} at ${width}px`).toBeLessThanOrEqual(0);
      for (const name of ["budget", "spending", "networth", "upcoming", "cashflow"]) {
        const box = await card(page, name).boundingBox();
        expect(box!.x + box!.width, `${name} at ${width}px (${scheme})`).toBeLessThanOrEqual(width + 0.5);
      }
    }
  }
});

test("budget, spending, next bills and the cash warning follow the data", async ({ page }) => {
  await seed(page);

  const budget = card(page, "budget");
  await expect(budget.getByTestId("home-budget-within")).toContainText("1 dentro do limite");
  await expect(budget.getByTestId("home-budget-near")).toContainText("0 perto do limite");
  await expect(budget.getByTestId("home-budget-over")).toContainText("1 estourou");
  const rows = budget.getByTestId("home-budget-row");
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText("Lazer"); // the most used first
  await expect(rows.first()).toHaveAttribute("data-state", "over");
  await expect(budget.getByRole("link", { name: "Abrir o orçamento" })).toBeVisible();

  const spending = card(page, "spending");
  await expect(spending.getByRole("group", { name: /^Lazer/ })).toContainText("120,00");
  await expect(spending.getByRole("group", { name: /^Mercado/ })).toContainText("50,00");
  await expect(spending.getByRole("link", { name: "Ver gastos detalhados" })).toHaveAttribute("href", /#\/relatorios\?.*periodo=este-mes/);

  await expect(card(page, "networth")).toBeVisible();
  await expect(card(page, "networth").getByRole("link", { name: "Ver patrimônio" })).toHaveAttribute("href", /aba=patrimonio/);

  const upcoming = card(page, "upcoming");
  await expect(upcoming.getByTestId("home-upcoming-row").first()).toContainText("Aluguel");
  await expect(upcoming.getByTestId("home-upcoming-row").first()).toContainText("5.000,00");

  await expect(card(page, "cashflow").getByTestId("home-cash-warning")).toContainText("fica abaixo de zero");
  await expect(card(page, "cashflow").getByRole("link", { name: "Ver a projeção de caixa" })).toHaveAttribute("href", /aba=caixa/);

  // Saving an entry reloads the cards: the Lazer spend is lowered by a refund-like income? No:
  // a new expense in Mercado moves its bar.
  await spend(page, "4000", "Feira 2", "Mercado"); // 90,00 total: near
  await expect(budget.getByTestId("home-budget-near")).toContainText("1 perto do limite");
  await expect(budget.getByTestId("home-budget-within")).toContainText("0 dentro do limite");
});

test("Personalizar toggles and reorders the cards, with the keyboard, and keeps the choice after a reload", async ({ page }) => {
  await goTo(page, "Início");
  await expect.poll(() => cardOrder(page)).toEqual(["budget", "spending", "networth", "upcoming"]);

  await page.getByRole("button", { name: "Personalizar" }).click();
  const customize = page.getByRole("dialog", { name: "Personalizar o início" });
  await expect(customize).toBeVisible();
  // The first card cannot go up and the last cannot go down.
  await expect(customize.getByRole("button", { name: "Subir o card Orçamento" })).toBeDisabled();
  await expect(customize.getByRole("button", { name: "Descer o card Caixa" })).toBeDisabled();

  await customize.getByRole("checkbox", { name: "Mostrar o card Gastos do mês" }).uncheck();
  // Reorder with the keyboard only: focus the button and press Enter.
  const up = customize.getByRole("button", { name: "Subir o card Próximas contas" });
  await up.focus();
  await page.keyboard.press("Enter");
  await expect(customize.getByRole("button", { name: "Subir o card Próximas contas" })).toBeFocused();
  await page.keyboard.press("Enter");
  await customize.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog(page)).toBeHidden();

  await expect.poll(() => cardOrder(page)).toEqual(["upcoming", "budget", "networth"]);
  await expect(card(page, "spending")).toHaveCount(0);

  // The mock keeps the layout per ledger across a reload, the way the ledger file does.
  await page.reload();
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Início");
  await expect.poll(() => cardOrder(page)).toEqual(["upcoming", "budget", "networth"]);

  // Back to the default.
  await page.getByRole("button", { name: "Personalizar" }).click();
  await page.getByRole("button", { name: "Voltar ao padrão" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Salvar" }).click();
  await expect.poll(() => cardOrder(page)).toEqual(["budget", "spending", "networth", "upcoming"]);
});

test("turning every card off leaves the summary and says so in the dialog", async ({ page }) => {
  await goTo(page, "Início");
  await page.getByRole("button", { name: "Personalizar" }).click();
  const customize = page.getByRole("dialog", { name: "Personalizar o início" });
  for (const name of ["Orçamento", "Gastos do mês", "Patrimônio", "Próximas contas", "Caixa"]) {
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
  await page.evaluate(() => ((window as unknown as { __mockHomeFail: string[] }).__mockHomeFail = ["Upcoming"]));
  await goTo(page, "Início");
  const upcoming = card(page, "upcoming");
  await expect(upcoming.getByRole("alert")).toContainText("Não foi possível carregar este card");
  await expect(card(page, "budget")).toBeVisible();
  await expect(card(page, "budget").getByRole("heading", { name: "Nenhum orçamento neste mês" })).toBeVisible();
  await expect(card(page, "spending").getByRole("heading", { name: "Nenhum gasto neste mês" })).toBeVisible();
  await expect(card(page, "networth")).toBeVisible();
  await expect(page.getByTestId("net-worth")).toBeVisible();
});
