import { expect, test } from "@playwright/test";
import { accountRow, createChecking, goTo, openLedger, openRegister, clickRowAction } from "./helpers";

// UX1-S6: small consistency fixes (Início metrics and button, the adjust-balance action, the picker).

test("Neste mês shows Recebi, Gastei and Sobrou as three metrics of the same size", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Início");
  await expect(page.getByTestId("month-stats").locator(".fp-metric")).toHaveCount(3);

  const boxes = await page.getByTestId("month-stats").locator(".fp-metric").evaluateAll((els) =>
    els.map((el) => {
      const value = el.querySelector("dd") as HTMLElement;
      return { size: getComputedStyle(value).fontSize, width: Math.round(el.getBoundingClientRect().width) };
    }),
  );
  expect(boxes).toHaveLength(3);
  expect(new Set(boxes.map((b) => b.size)).size).toBe(1);
  expect(new Set(boxes.map((b) => b.width)).size).toBe(1);
});

test("in a narrow window the three month metrics stack together, none left alone", async ({ page }) => {
  await page.setViewportSize({ width: 560, height: 800 });
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Início");
  await expect(page.getByTestId("month-stats").locator(".fp-metric")).toHaveCount(3);
  const tops = await page.getByTestId("month-stats").locator(".fp-metric").evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().top)));
  // Either all on one row or all on their own row: never two on a row and one alone.
  const rows = new Set(tops).size;
  expect([1, 3]).toContain(rows);
});

test("Personalizar is a secondary button", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Início");
  await expect(page.getByRole("button", { name: "Personalizar" })).toHaveClass(/fp-btn--secondary/);
});

test("Ajustar saldo inicial has a visible label in the Contas list and in the register", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Contas");
  await clickRowAction(accountRow(page, "Nubank").getByRole("button", { name: "Mais ações: Nubank", exact: true }));
  const adjust = page.getByRole("menuitem", { name: "Ajustar saldo inicial" });
  await expect(adjust).toContainText("Ajustar saldo inicial");
  await expect(adjust.locator("svg.lucide-scale")).toHaveCount(1);
  await expect(page.locator("svg.lucide-flag")).toHaveCount(0);

  await openRegister(page, "Nubank");
  await expect(page.getByRole("button", { name: "Ajustar saldo inicial" }).locator("svg.lucide-scale")).toHaveCount(1);
});

test("the picker keeps delete in the row menu and centers the column", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("button", { name: "Excluir o livro Pessoal" })).toHaveCount(0);
  const column = page.locator("main.picker > ul");
  const box = await column.boundingBox();
  const viewport = page.viewportSize()!;
  expect(box).not.toBeNull();
  const top = box!.y;
  const bottom = viewport.height - (box!.y + box!.height);
  expect(Math.abs(top - bottom)).toBeLessThan(viewport.height * 0.45);
  expect(top).toBeGreaterThan(60);

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Excluir o livro Pessoal" }).click();
  await expect(page.getByRole("dialog", { name: /Excluir/ })).toBeVisible();
});
