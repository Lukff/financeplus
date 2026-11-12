import { expect, test } from "@playwright/test";
import { accountRow, createChecking, goTo, openLedger } from "./helpers";

test("create account → enter an expense → see the balance change", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000"); // through the dialog: creating it is the subject
  await expect(accountRow(page, "Nubank")).toContainText("R$ 1.000,00");

  await page.keyboard.press("n");
  const dialog = page.getByRole("dialog", { name: "Novo lançamento" });
  await expect(dialog).toBeVisible();
  await expect(page.getByLabel("Quanto")).toBeFocused();

  await page.getByLabel("Quanto").fill("5000");
  await expect(page.getByLabel("Quanto")).toHaveValue("50,00");
  await page.getByLabel("Descrição").fill("Almoço");
  await expect(page.getByLabel("Saiu de")).toContainText("Nubank");
  await page.keyboard.press("Enter");

  await expect(dialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "Gasto de R$ 50,00 salvo" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 950,00");
});

test("G, R and T pick the form; Recebi raises a balance and Transferi moves money", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }, { name: "Inter" }] });
  await goTo(page, "Contas");

  await page.keyboard.press("r");
  await expect(page.getByRole("button", { name: /Recebi/ })).toHaveAttribute("aria-pressed", "true");
  await page.getByLabel("Quanto").fill("250000");
  await page.getByLabel("Foi para").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 3.500,00");

  await page.keyboard.press("t");
  await expect(page.getByRole("button", { name: /Transferi/ })).toHaveAttribute("aria-pressed", "true");
  await page.getByLabel("Quanto").fill("100000");
  await page.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await page.getByLabel("Foi para").selectOption({ label: "Inter" });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 2.500,00");
  await expect(accountRow(page, "Inter")).toContainText("R$ 1.000,00");
});

test("Ctrl+Enter saves and opens a clean form for the next entry", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("1000");
  await page.getByLabel("Descrição").fill("Café");
  await page.keyboard.press("Control+Enter");

  await expect(page.getByRole("status").filter({ hasText: "Gasto de R$ 10,00 salvo" })).toBeVisible();
  await expect(page.getByRole("dialog")).toBeVisible();
  await expect(page.getByLabel("Quanto")).toHaveValue("");
  await expect(page.getByLabel("Descrição")).toHaveValue("");
  await expect(page.getByLabel("Quanto")).toBeFocused();

  await page.getByLabel("Quanto").fill("2000");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await goTo(page, "Contas");
  await expect(accountRow(page, "Nubank")).toContainText("R$ 970,00");
});

test("Esc closes a clean form and asks before discarding a dirty one", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });

  await page.keyboard.press("n");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();

  await page.keyboard.press("n");
  await page.getByLabel("Quanto").fill("1500");
  await page.keyboard.press("Escape");
  await expect(page.getByText("Descartar este lançamento?")).toBeVisible();
  await expect(page.getByRole("dialog")).toBeVisible();

  await page.getByRole("button", { name: "Continuar editando" }).click();
  await expect(page.getByLabel("Quanto")).toHaveValue("15,00");

  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Descartar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 1.000,00");
});

test("an entry that the core refuses stays open with the translated message", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }, { name: "Inter" }] });

  await page.keyboard.press("t");
  await page.getByLabel("Quanto").fill("1000");
  await page.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await page.getByLabel("Foi para").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Escolha duas contas diferentes." })).toBeVisible();
  await expect(page.getByRole("dialog")).toBeVisible();
});

test("with no account yet, the form sends the user to Contas", async ({ page }) => {
  await openLedger(page);
  await page.getByRole("button", { name: "Novo lançamento" }).first().click();
  await expect(page.getByText(/Cadastre uma conta antes de lançar/)).toBeVisible();
  await page.getByRole("button", { name: "Ir para Contas" }).click();
  await expect(page.getByRole("heading", { name: "Contas", exact: true })).toBeVisible();
});
