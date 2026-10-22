import { expect, test } from "@playwright/test";
import { createChecking, openLedger, openRegister, registerRow } from "./helpers";

test("categories and other tags can be created on the fly while editing an entry", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("2500");
  await page.getByLabel("Descrição").fill("Pousada");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await openRegister(page, "Nubank");

  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });

  await dialog.getByRole("button", { name: "Categoria", exact: true }).click();
  await page.locator(".fp-popover input").fill("Viagem");
  await page.getByRole("option", { name: "Criar “Viagem”" }).click();

  // A ledger with no custom tag group yet still lets the user create an "other" tag.
  await dialog.getByText("Mais detalhes").click();
  await dialog.getByRole("button", { name: "Outras tags" }).click();
  await page.locator(".fp-popover input").fill("Fim de semana");
  await page.getByRole("option", { name: "Criar “Fim de semana”" }).click();
  await page.keyboard.press("Escape");

  await dialog.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  const row = registerRow(page, "Pousada");
  await expect(row).toContainText("Viagem");
  await expect(row).toContainText("Fim de semana");
});
