import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

const bar = (page: Page) => page.getByTestId("command-bar");
const input = (page: Page) => bar(page).getByRole("combobox");

test.beforeEach(async ({ page }) => {
  await openLedger(page);
});

test("Ctrl+K opens the bar in command mode with suggestions; Esc closes it and returns focus", async ({ page }) => {
  const trigger = page.getByRole("link", { name: /Contas/ }).first();
  await trigger.focus();
  await page.keyboard.press("Control+k");
  await expect(bar(page)).toBeVisible();
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toHaveValue("");
  await expect(bar(page).getByText("Sugestões")).toBeVisible();
  await expect(bar(page).getByRole("option").first()).toHaveAttribute("aria-selected", "true");

  await page.keyboard.press("Escape");
  await expect(bar(page)).toBeHidden();
  await expect(trigger).toBeFocused();

  // Ctrl+K again toggles it shut.
  await page.keyboard.press("Control+k");
  await expect(bar(page)).toBeVisible();
  await page.keyboard.press("Control+k");
  await expect(bar(page)).toBeHidden();
});

test("typing filters by group, accent-insensitive, and Enter goes to the screen", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("configuracoes");
  await expect(bar(page).getByText("Telas")).toBeVisible();
  await expect(bar(page).getByRole("option", { name: /Ir para Configurações/ })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(bar(page)).toBeHidden();
  await expect(page.getByRole("heading", { level: 1, name: "Configurações" })).toBeVisible();

  // The pick is now the first recent command.
  await page.keyboard.press("Control+k");
  await expect(bar(page).getByText("Recentes")).toBeVisible();
  await expect(bar(page).getByRole("option").first()).toContainText("Ir para Configurações");
});

test("actions run from the bar and show their own shortcut", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("gastei");
  const option = bar(page).getByRole("option", { name: /Gastei/ });
  await expect(option.locator("kbd")).toHaveText("G");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog", { name: /Gastei|Novo lançamento/ })).toBeVisible();

  // Over an open dialog Ctrl+K does nothing.
  await page.keyboard.press("Control+k");
  await expect(bar(page)).toBeHidden();
});

test("Nova conta and Nova tag open their dialog on their screen", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("nova conta");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { level: 1, name: "Contas" })).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" })).toBeVisible();
  await page.keyboard.press("Escape");

  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("nova tag");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog", { name: "Nova tag" })).toBeVisible();
});

test("settings toggle in place and show their state", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("largura");
  const width = bar(page).getByRole("option", { name: /largura/ });
  await expect(width).toContainText("Desligado");
  await page.keyboard.press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-width", "full");

  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("tema escuro");
  await page.keyboard.press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially("tema");
  await expect(bar(page).getByRole("option", { name: /Tema: Escuro/ })).toContainText("Atual");
});

test("Ctrl+K and / are listed in the shortcuts dialog", async ({ page }) => {
  await page.keyboard.press("?");
  const dialog = page.getByRole("dialog", { name: "Atalhos do teclado" });
  await expect(dialog.getByText("Abrir a barra de comandos")).toBeVisible();
  await expect(dialog.getByText("Pesquisar contas, tags, favorecidos e lançamentos")).toBeVisible();
});

test.describe("search mode", () => {
  test.beforeEach(async ({ page }) => {
    // A fresh page: the outer beforeEach opened the ledger without these.
    await page.goto("about:blank");
    await openLedger(page, {
      accounts: [
        { name: "Nubank", opening: 100000 },
        { name: "Carteira", opening: 5000 },
      ],
      tags: [{ name: "Casa" }, { name: "Mercado", parent: "Casa" }],
      entries: [
        { amount: 4590, description: "Padaria do bairro", date: "2026-11-02" },
        { amount: 12000, description: "Mercado semanal", date: "2026-11-03" },
        ...Array.from({ length: 6 }, (_, i) => ({
          amount: 1000 + i,
          description: `Café ${i + 1}`,
          date: "2026-11-04",
        })),
      ],
    });
  });

  test("/ opens search mode with / typed; deleting it switches to commands and typing it comes back", async ({
    page,
  }) => {
    await page.keyboard.press("/");
    await expect(bar(page)).toBeVisible();
    await expect(input(page)).toHaveValue("/");
    await expect(bar(page).getByText(/Digite o nome de uma conta/)).toBeVisible();
    await input(page).press("Backspace");
    await expect(bar(page).getByText("Sugestões")).toBeVisible();
    await input(page).pressSequentially("/");
    await expect(bar(page).getByText(/Digite o nome de uma conta/)).toBeVisible();
  });

  test("finds accounts, tags and entries by name, accent-insensitive, and opens them", async ({ page }) => {
    await page.keyboard.press("/");
    await input(page).pressSequentially("mercado");
    await expect(bar(page).getByText("Tags")).toBeVisible();
    await expect(bar(page).getByRole("option", { name: /Casa > Mercado/ })).toBeVisible();
    await expect(bar(page).getByRole("option", { name: /Mercado semanal/ })).toBeVisible();

    await input(page).fill("/nubank");
    await expect(bar(page).getByText("Contas")).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/#\/contas\/\d+$/);

    // The account is now a recent pick of search mode.
    await page.keyboard.press("/");
    await expect(bar(page).getByText("Recentes")).toBeVisible();
    await expect(bar(page).getByRole("option").first()).toContainText("Nubank");
  });

  test("an amount finds the entry and opens its register with it selected", async ({ page }) => {
    await page.keyboard.press("/");
    await input(page).pressSequentially("R$ 45,90");
    const entry = bar(page).getByRole("option", { name: /Padaria do bairro/ });
    await expect(entry).toBeVisible();
    await entry.click();
    await expect(page).toHaveURL(/lancamento=\d+/);
    await expect(page.locator('[role="row"][aria-selected="true"]')).toContainText("Padaria do bairro");
  });

  test("a group with more than five shows Ver todos, which opens the filtered list", async ({ page }) => {
    await page.keyboard.press("/");
    await input(page).pressSequentially("cafe");
    await expect(bar(page).getByRole("option", { name: /Café/ })).toHaveCount(5);
    await bar(page).getByRole("option", { name: "Ver todos (6)" }).click();
    await expect(page).toHaveURL(/#\/lancamentos\?texto=cafe/);
    await expect(page.getByRole("textbox", { name: /Texto|Buscar|Pesquisar/ }).first()).toHaveValue("cafe");
  });

  test("nothing found says so", async ({ page }) => {
    await page.keyboard.press("/");
    await input(page).pressSequentially("xyzw");
    await expect(bar(page).getByText("Nada encontrado com “xyzw”.")).toBeVisible();
  });
});
