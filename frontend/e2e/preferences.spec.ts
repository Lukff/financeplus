import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// T13 (decided 12/11/2026): personal preferences live in the ledger (its profile), not in the machine.

const html = (page: import("@playwright/test").Page) => page.locator("html");

test("theme and width belong to each ledger", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Configurações");
  await page.getByRole("group", { name: "Tema" }).getByRole("button", { name: "Escuro" }).click();
  await page.getByRole("group", { name: "Largura do conteúdo" }).getByRole("button", { name: "Largura total" }).click();
  await expect(html(page)).toHaveAttribute("data-theme", "dark");
  await expect(html(page)).toHaveAttribute("data-width", "full");

  // Another ledger has its own width; it has no theme yet, so it starts from the one last used here.
  await page.getByRole("button", { name: /Trocar de livro/ }).click();
  await expect(html(page)).toHaveAttribute("data-theme", "dark"); // the picker keeps the machine's last theme
  await page.getByRole("button", { name: "Abrir o livro Família" }).click();
  await expect(html(page)).toHaveAttribute("data-width", "centered");
  await goTo(page, "Configurações");
  await page.getByRole("group", { name: "Tema" }).getByRole("button", { name: "Claro" }).click();
  await expect(html(page)).toHaveAttribute("data-theme", "light");

  // Back in the first one: its own choices return.
  await page.getByRole("button", { name: /Trocar de livro/ }).click();
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(html(page)).toHaveAttribute("data-theme", "dark");
  await expect(html(page)).toHaveAttribute("data-width", "full");
});

test("values this machine kept before are copied into the ledger once", async ({ page }) => {
  await page.addInitScript(() => {
    if (sessionStorage.getItem("seeded")) return;
    sessionStorage.setItem("seeded", "1");
    localStorage.setItem("financeplus.theme", "dark");
    localStorage.setItem("financeplus.contentWidth", "full");
    localStorage.setItem("financeplus.payFrom.7", "3");
  });
  await openLedger(page);
  await expect(html(page)).toHaveAttribute("data-theme", "dark");
  await expect(html(page)).toHaveAttribute("data-width", "full");
  // The old width and card keys are gone; the theme key stays as the picker's copy.
  await expect
    .poll(() => page.evaluate(() => [localStorage.getItem("financeplus.contentWidth"), localStorage.getItem("financeplus.payFrom.7")]))
    .toEqual([null, null]);
  expect(await page.evaluate(() => localStorage.getItem("financeplus.theme"))).toBe("dark");

  // Now the ledger has them: a reload and a new open do not need the machine's copy.
  await page.evaluate(() => localStorage.removeItem("financeplus.theme"));
  await page.reload();
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(html(page)).toHaveAttribute("data-theme", "dark");
  await expect(html(page)).toHaveAttribute("data-width", "full");
});
