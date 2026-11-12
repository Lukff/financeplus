import { expect, test } from "@playwright/test";
import { createChecking, openLedger, openRegister, registerRow } from "./helpers";

test("one Tags field, tags are created on the fly while editing and combine as separate trees", async ({ page }) => {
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
  await page.getByRole("option", { name: "Criar “Viagem”" }).click();
  await page.locator(".fp-popover input").fill("Fim de semana");
  await page.getByRole("option", { name: "Criar “Fim de semana”" }).click();
  await page.keyboard.press("Escape");

  // Each created tag is a tree of its own, so a third one combines too.
  await tags.click();
  await page.locator(".fp-popover input").fill("Lazer");
  await page.getByRole("option", { name: "Criar “Lazer”" }).click();
  await page.keyboard.press("Escape");

  await dialog.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  const row = registerRow(page, "Pousada");
  await expect(row).toContainText("Fim de semana");
  await expect(row.getByTestId("tags-more")).toHaveAttribute("title", /Lazer.*Viagem|Viagem.*Lazer/);
});
