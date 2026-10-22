import { expect, test } from "@playwright/test";
import { createChecking, openLedger, openRegister, registerRow } from "./helpers";

test("categories and other tags share one Tags field and can be created on the fly while editing", async ({ page }) => {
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

  // One field for everything: no separate "Categoria" / "Outras tags" fields.
  await expect(dialog.getByRole("button", { name: "Categoria", exact: true })).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: "Outras tags", exact: true })).toHaveCount(0);

  const tags = dialog.getByRole("button", { name: "Tags", exact: true });
  await tags.click();
  await page.locator(".fp-popover input").fill("Viagem");
  await page.getByRole("option", { name: "Criar “Viagem” em Categorias" }).click();

  // A ledger with no custom tag group yet still lets the user create an "other" tag.
  await tags.click();
  await page.locator(".fp-popover input").fill("Fim de semana");
  await page.getByRole("option", { name: "Criar “Fim de semana” em Outras tags" }).click();
  await page.keyboard.press("Escape");

  // Picking a second category swaps the first one.
  await tags.click();
  await page.locator(".fp-popover input").fill("Lazer");
  await page.getByRole("option", { name: "Criar “Lazer” em Categorias" }).click();

  await dialog.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  const row = registerRow(page, "Pousada");
  await expect(row).toContainText("Lazer");
  await expect(row).not.toContainText("Viagem");
  await expect(row).toContainText("Fim de semana");
});
