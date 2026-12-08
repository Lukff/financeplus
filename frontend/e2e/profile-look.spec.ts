import { expect, test } from "@playwright/test";

test("a profile gets its color and icon on create and changes them in settings", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Novo perfil" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Nome").fill("Ateliê");
  await dialog.getByRole("button", { name: "Laranja" }).click();
  await dialog.getByRole("button", { name: "Loja" }).click();
  await dialog.getByRole("button", { name: /^Criar/ }).click();

  const menu = page.getByRole("button", { name: /^Perfil Ateliê/ });
  await expect(menu.locator(".fp-avatar--orange .lucide-store")).toBeVisible();

  await page.getByRole("link", { name: "Configurações" }).click();
  const card = page.getByTestId("settings-look");
  await expect(card.getByRole("button", { name: "Laranja" })).toHaveAttribute("aria-pressed", "true");
  await card.getByRole("button", { name: "Verde" }).press("Enter");
  await expect(menu.locator(".fp-avatar--green .lucide-store")).toBeVisible();

  await menu.click();
  await page.getByRole("menuitem", { name: "Trocar de perfil" }).click();
  await expect(page.getByRole("button", { name: "Abrir o perfil Ateliê" }).locator(".fp-avatar--green")).toBeVisible();
});
