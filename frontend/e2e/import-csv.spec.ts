import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, CARD, dropFile, goTo, openLedger, sample } from "./helpers";

// The generic CSV importer on the mock bindings: the two Nubank layouts reproduced with invented
// data in testdata/importers/csv (the real files never enter the repository).

const csv = (name: string) => readFileSync(new URL(`../../testdata/importers/csv/${name}`, import.meta.url), "utf-8");
const ACCOUNT_CSV = "nubank-account.csv";
const CARD_CSV = "nubank-card.csv";

const map = (page: Page) => page.getByTestId("import-map");

async function drop(page: Page, name: string, content: string | Buffer) {
  await goTo(page, "Importar");
  await dropFile(page, name, content);
}

async function review(page: Page, account: string) {
  await page.getByLabel("Em qual conta entra?").selectOption({ label: account });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

test("a CSV nobody recognizes opens the mapping step with a guess and a preview", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));

  await expect(map(page)).toBeVisible();
  await expect(page.getByLabel("Separador de campos")).toHaveValue(",");
  await expect(page.getByLabel("Formato da data")).toHaveValue("DD/MM/YYYY");
  await expect(page.getByLabel("Data", { exact: true })).toHaveValue("0");
  await expect(page.getByLabel("Coluna do valor")).toHaveValue("1");
  await expect(page.getByLabel("Identificador (opcional)")).toHaveValue("2");
  await expect(page.getByLabel("Separador decimal")).toHaveValue(".");
  await expect(page.getByTestId("map-raw").getByRole("row")).toHaveCount(7);
  await expect(page.getByTestId("map-read").getByRole("row")).toHaveCount(7);
  await expect(page.getByTestId("map-continue")).toBeEnabled();
  if (process.env.SHOT) {
    await page.setViewportSize({ width: 1280, height: 2300 });
    await page.screenshot({ path: process.env.SHOT });
  }
});

test("the account layout maps, imports, and the same file again is all duplicates", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await page.getByTestId("map-name").fill("Nubank conta");
  await page.getByTestId("map-continue").click();
  await expect(page.getByTestId("file-source")).toHaveText("CSV");
  await review(page, "Nubank");
  await expect(page.getByTestId("sum-create")).toHaveText("22");
  await page.getByRole("button", { name: "Importar 22 lançamentos" }).click();
  await expect(page.getByText("22 lançamentos importados")).toBeVisible();

  // The saved profile is suggested for the next file with the same header, with its account.
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await expect(page.getByLabel("Mapeamento salvo")).toHaveValue("1");
  await page.getByTestId("map-continue").click();
  await expect(page.getByLabel("Em qual conta entra?")).toHaveValue(/\d+/);
  await expect(page.getByText("Sugerida:")).toBeVisible();
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByTestId("sum-create")).toHaveText("0");
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(22);
});

test("the card layout: purchases come positive, the sign is inverted and the preview says so", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank cartão", kind: "credit_card" }] });
  await drop(page, CARD_CSV, csv(CARD_CSV));
  await expect(page.getByLabel("Formato da data")).toHaveValue("YYYY-MM-DD");
  await expect(page.getByLabel("Separador decimal")).toHaveValue(",");
  const first = page.getByTestId("map-read").getByRole("row").nth(1);
  await expect(first).toContainText("39,99");
  await expect(first).not.toContainText("−");

  await page.getByRole("button", { name: "Fatura de cartão" }).click();
  await page.getByText("Inverter o sinal").click();
  await expect(first).toContainText("−");
  await expect(page.getByText("Negativo é compra")).toBeVisible();
  await page.getByTestId("map-continue").click();
  await review(page, "Nubank cartão");
  await expect(page.getByTestId("sum-create")).toHaveText("43");
});

test("a line that cannot be read blocks the mapping, naming the line", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await page.getByLabel("Formato da data").selectOption("YYYY-MM-DD");
  await expect(page.getByTestId("map-problem")).toContainText("Data inválida na linha 2");
  await expect(page.getByTestId("map-continue")).toBeDisabled();
  await page.getByLabel("Formato da data").selectOption("DD/MM/YYYY");
  await page.getByLabel("Separador decimal").selectOption(",");
  await expect(page.getByTestId("map-problem")).toContainText("Valor inválido na linha 2");
  await expect(page.getByTestId("map-continue")).toBeDisabled();
});

test("a column left unchosen says what is missing", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await page.getByLabel("Descrição", { exact: true }).selectOption("-1");
  await expect(page.getByTestId("map-problem")).toContainText("Falta escolher a coluna da descrição");
  await expect(page.getByTestId("map-continue")).toBeDisabled();
});

test("the CSV of a period after its OFX gives duplicates, and a changed text is a possible duplicate", async ({
  page,
}) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Nubank cartão", kind: "credit_card" }] });
  await drop(page, ACCOUNT, sample(ACCOUNT));
  await review(page, "Nubank");
  await page.getByRole("button", { name: "Importar 22 lançamentos" }).click();
  await expect(page.getByText("22 lançamentos importados")).toBeVisible();

  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await page.getByTestId("map-continue").click();
  await review(page, "Nubank");
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(22);

  // The card: the CSV title differs from the OFX memo on one line.
  await drop(page, CARD, sample(CARD));
  await review(page, "Nubank cartão");
  await page.getByRole("button", { name: /^Importar \d+ lançamentos$/ }).click();
  await expect(page.getByText("43 lançamentos importados")).toBeVisible();
  const changed = csv(CARD_CSV).replace("Telecom Exemplo Flex", "TELECOM EXEMPLO FLEX SP");
  await drop(page, CARD_CSV, changed);
  await page.getByRole("button", { name: "Fatura de cartão" }).click();
  await page.getByText("Inverter o sinal").click();
  await page.getByTestId("map-continue").click();
  await review(page, "Nubank cartão");
  await expect(page.locator('[data-status="possible_duplicate"]')).toHaveCount(1);
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(42);
  await expect(page.getByTestId("sum-create")).toHaveText("0");
});

test("a saved mapping can be renamed and deleted", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await page.getByTestId("map-name").fill("Primeiro nome");
  await page.getByTestId("map-continue").click();
  await expect(page.getByTestId("file-source")).toHaveText("CSV");
  await page.getByRole("button", { name: "Cancelar" }).click();

  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await expect(page.getByLabel("Mapeamento salvo")).toHaveValue("1");
  await page.getByTestId("map-name").fill("Segundo nome");
  await page.getByRole("button", { name: "Renomear" }).click();
  await expect(page.getByLabel("Mapeamento salvo").locator("option", { hasText: "Segundo nome" })).toHaveCount(1);

  await page.getByTestId("map-delete").click();
  await page.getByTestId("map-delete").click();
  await expect(page.getByLabel("Mapeamento salvo")).toHaveValue("0");
  await expect(page.getByLabel("Mapeamento salvo").locator("option")).toHaveCount(1);
});

test("a name taken by another mapping is refused", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await drop(page, ACCOUNT_CSV, csv(ACCOUNT_CSV));
  await page.getByTestId("map-name").fill("Conta");
  await page.getByTestId("map-continue").click();
  await page.getByRole("button", { name: "Cancelar" }).click();

  await drop(page, CARD_CSV, csv(CARD_CSV));
  await page.getByTestId("map-name").fill("conta");
  await page.getByTestId("map-continue").click();
  await expect(page.getByText("Já existe um mapeamento com este nome.")).toBeVisible();
  await expect(map(page)).toBeVisible();
});

test("a semicolon file in Windows-1252 with rows to skip and separate in and out columns", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Banco" }] });
  const bytes = readFileSync(new URL("../../testdata/importers/csv/semicolon-1252.csv", import.meta.url));
  await drop(page, "extrato.csv", bytes);
  await expect(page.getByLabel("Separador de campos")).toHaveValue(";");
  await expect(page.getByLabel("Codificação")).toHaveValue("windows-1252");
  await expect(page.getByLabel("Linhas a ignorar no início")).toHaveValue("2");
  await page.getByLabel("Linhas a ignorar no fim").fill("1");
  await page.getByRole("button", { name: "Entrada e saída separadas" }).click();
  await page.getByLabel("Formato da data").selectOption("DD/MM/YY");
  await page.getByLabel("Separador de milhar").selectOption(".");
  await expect(page.getByTestId("map-read").getByRole("row")).toHaveCount(4);
  await expect(page.getByTestId("map-read")).toContainText("Salário exemplo");
  await expect(page.getByTestId("map-read")).toContainText("1.200,50");
  await page.getByTestId("map-continue").click();
  await review(page, "Banco");
  await expect(page.getByTestId("sum-create")).toHaveText("3");
});
