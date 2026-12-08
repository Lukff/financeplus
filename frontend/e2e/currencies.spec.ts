import { expect, test, type Page } from "@playwright/test";
import { accountRow, goTo, openLedger, openQuickEntry, switchLedger } from "./helpers";

// M9: a ledger has a main currency; some accounts can count in another one. Amounts of such an account
// show in its own currency, with "≈" the main currency beside its balance, and every total is in the
// main currency at the newest rate.

async function newUsdAccount(page: Page) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await dialog.getByText("Dólar ($)", { exact: true }).click();
  await dialog.getByLabel("Nome", { exact: true }).fill("Conta USD");
  await dialog.getByLabel(/Quanto tem nela hoje/).fill("100000");
  // No rate yet: the main-currency value of the opening balance is asked for.
  await dialog.getByLabel("Equivalente em BRL").fill("550000");
  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();
}

test("a dollar account in a real ledger: opening balance, spending, a transfer and the rates", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 1000000 }] });
  await newUsdAccount(page);

  const usd = accountRow(page, "Conta USD");
  await expect(usd).toContainText("$ 1.000,00");
  await expect(usd).toContainText("≈ R$ 5.500,00");
  await expect(accountRow(page, "Nubank")).not.toContainText("≈");

  // Spending in dollars: the reais value comes from the newest rate (5,50) and can be changed.
  await openQuickEntry(page, "Gastei");
  const entry = page.getByRole("dialog");
  await entry.getByLabel("Saiu de").selectOption({ label: "Conta USD" });
  await entry.getByLabel("Quanto").fill("2000");
  await expect(entry.getByLabel("Equivalente em BRL")).toHaveValue("110,00");
  await entry.getByLabel("Descrição").fill("Almoço na viagem");
  await entry.getByRole("button", { name: /^Salvar/ }).click();
  await expect(entry).toBeHidden();
  await expect(usd).toContainText("$ 980,00");
  await expect(usd).toContainText("≈ R$ 5.390,00");

  // Buying dollars: both amounts are typed and the resulting rate is shown.
  await openQuickEntry(page, "Transferi");
  const transfer = page.getByRole("dialog");
  await transfer.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await transfer.getByLabel("Foi para").selectOption({ label: "Conta USD" });
  await transfer.getByLabel("Saiu (BRL)").fill("60000");
  await transfer.getByLabel("Entrou (USD)").fill("10000");
  await expect(transfer).toContainText("1 USD = R$ 6,00");
  await transfer.getByLabel("Descrição").fill("Compra de dólares");
  await transfer.getByRole("button", { name: /^Salvar/ }).click();
  await expect(transfer).toBeHidden();

  // The newest rate (6,00) converts the dollar balance; the total is in reais.
  await expect(usd).toContainText("$ 1.080,00");
  await expect(usd).toContainText("≈ R$ 6.480,00");
  await expect(accountRow(page, "Nubank")).toContainText("R$ 9.400,00");

  // Settings lists the rates the entries used, newest first.
  await goTo(page, "Configurações");
  // The card shows the rate in effect; the history dialog lists every rate, newest first.
  const rates = page.getByTestId("rates");
  await expect(rates.getByTestId("rate-current")).toHaveCount(1);
  await expect(rates).toContainText("1 USD = R$ 6,00");
  await expect(rates).not.toContainText("1 USD = R$ 5,50");
  await rates.getByRole("button", { name: /Ver histórico \(3\)/ }).click();
  const history = page.getByTestId("rates-history");
  await expect(history.getByTestId("rate-item")).toHaveCount(3);
  await expect(history.getByTestId("rate-item").first()).toContainText("1 USD = R$ 6,00");
  await expect(history).toContainText("1 USD = R$ 5,50");
  await page.keyboard.press("Escape");

  // The command bar finds the rates by name and by "configurações", without taking the place of
  // "Ir para Configurações" (covered in command-bar.spec.ts).
  await goTo(page, "Início");
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox", { name: "Barra de comandos" }).pressSequentially("cotacoes");
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("rates")).toBeInViewport();
});

test("a ledger kept in dollars formats its totals in dollars and converts a real account", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);
  await page.getByRole("button", { name: "Novo perfil" }).click();
  const create = page.getByRole("dialog");
  await create.getByLabel("Nome do perfil").fill("Viagem");
  await create.getByText("Dólar americano ($)", { exact: true }).click();
  await create.getByRole("button", { name: "Criar perfil" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();

  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  let dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Checking");
  await dialog.getByLabel(/Quanto tem nela hoje/).fill("200000");
  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Checking")).toContainText("$ 2.000,00");
  await expect(accountRow(page, "Checking")).not.toContainText("≈");

  await page.getByRole("button", { name: "Nova conta" }).first().click();
  dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await dialog.getByText("Real (R$)", { exact: true }).click();
  await dialog.getByLabel("Nome", { exact: true }).fill("Conta BRL");
  await dialog.getByLabel(/Quanto tem nela hoje/).fill("100000");
  await dialog.getByLabel("Equivalente em USD").fill("20000");
  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();

  await expect(accountRow(page, "Conta BRL")).toContainText("R$ 1.000,00");
  await expect(accountRow(page, "Conta BRL")).toContainText("≈ $ 200,00");
  await expect(page.getByText("$ 2.200,00").first()).toBeVisible();
});
