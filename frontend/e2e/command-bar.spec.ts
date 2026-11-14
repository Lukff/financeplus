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
  await expect(input(page)).toHaveValue(">");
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
  await input(page).pressSequentially(" configuracoes");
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
  await input(page).pressSequentially(" gastei");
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
  await input(page).pressSequentially(" nova conta");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { level: 1, name: "Contas" })).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" })).toBeVisible();
  await page.keyboard.press("Escape");

  await page.keyboard.press("Control+k");
  await input(page).pressSequentially(" nova tag");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog", { name: "Nova tag" })).toBeVisible();
});

test("settings toggle in place and show their state", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially(" largura");
  const width = bar(page).getByRole("option", { name: /largura/ });
  await expect(width).toContainText("Desligado");
  await page.keyboard.press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-width", "full");

  await page.keyboard.press("Control+k");
  await input(page).pressSequentially(" tema escuro");
  await page.keyboard.press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.keyboard.press("Control+k");
  await input(page).pressSequentially(" tema");
  await expect(bar(page).getByRole("option", { name: /Tema: Escuro/ })).toContainText("Atual");
});

test("deleting the > switches to search mode, and Ctrl+K is listed in the shortcuts dialog", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await input(page).press("Backspace");
  await expect(bar(page).getByText(/pesquisa de contas, tags e lançamentos ainda não existe/)).toBeVisible();
  await input(page).pressSequentially(">");
  await expect(bar(page).getByRole("option").first()).toBeVisible();
  await page.keyboard.press("Escape");

  await page.keyboard.press("?");
  await expect(page.getByRole("dialog", { name: "Atalhos do teclado" }).getByText("Abrir a barra de comandos")).toBeVisible();
});
