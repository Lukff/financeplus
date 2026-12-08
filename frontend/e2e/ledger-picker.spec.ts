import { expect, test } from "@playwright/test";

// The ledger picker: the whole row opens a ledger, the rest is in its "⋯" menu, adding from a sync
// folder is in the menu next to "Novo perfil", and a long list scrolls without hiding the buttons.

test("a row opens its ledger; rename, password and delete are in the row menu", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("button", { name: "Abrir o perfil Pessoal" })).toBeFocused(); // the last opened one
  const row = page.getByRole("listitem").filter({ hasText: "Família" });
  await expect(row.getByRole("button")).toHaveCount(2); // the row itself and "⋯"
  await row.getByRole("button", { name: "Mais ações: Família", exact: true }).click();
  await expect(page.getByRole("menuitem")).toHaveText(["Renomear", "Senha", "Excluir"]);
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Abrir o perfil Família" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
});

test("the preselected row has focus but no ring until the keyboard moves", async ({ page }) => {
  await page.goto("/");
  const first = page.getByRole("button", { name: "Abrir o perfil Pessoal" });
  await expect(first).toBeFocused();
  await expect(first).toHaveCSS("outline-style", "none");
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab");
  await expect(first).toBeFocused();
  await expect(first).toHaveCSS("outline-style", "solid");
});

test("many ledgers: the list scrolls and the add buttons stay reachable", async ({ page }) => {
  await page.addInitScript(() => {
    (globalThis as { __mockExtraLedgers?: string[] }).__mockExtraLedgers = Array.from(
      { length: 18 },
      (_, i) => `Perfil de teste ${i + 1}`,
    );
  });
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  await expect(page.getByRole("button", { name: /^Abrir o perfil/ })).toHaveCount(20);
  await expect(page.getByRole("button", { name: "Novo perfil" })).toBeInViewport();
  await expect(page.getByRole("button", { name: "Abrir o perfil Pessoal" })).toBeInViewport();
  // The last ledger is reached by scrolling the list, with the title and the buttons still in view.
  await page.getByRole("button", { name: "Abrir o perfil Perfil de teste 18" }).scrollIntoViewIfNeeded();
  await expect(page.getByRole("button", { name: "Abrir o perfil Perfil de teste 18" })).toBeInViewport();
  await expect(page.getByRole("button", { name: "Novo perfil" })).toBeInViewport();
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
  await page.screenshot({ path: "test-results/ledger-picker-many.png" });
});
