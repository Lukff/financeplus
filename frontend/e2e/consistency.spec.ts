import { expect, test } from "@playwright/test";
import { accountRow, goTo, openLedger, openRegister, clickRowAction } from "./helpers";

// Início metrics layout, Contas row density, and ledger picker spacing.

test("Neste mês shows Recebi, Gastei and Sobrou as three equal metrics, never one left alone at 960 px; Personalizar is secondary", async ({
  page,
}) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await goTo(page, "Início");
  await expect(page.getByTestId("month-stats").locator(".fp-metric")).toHaveCount(3);

  const boxes = await page
    .getByTestId("month-stats")
    .locator(".fp-metric")
    .evaluateAll((els) =>
      els.map((el) => {
        const value = el.querySelector("dd") as HTMLElement;
        return { size: getComputedStyle(value).fontSize, width: Math.round(el.getBoundingClientRect().width) };
      }),
    );
  expect(boxes).toHaveLength(3);
  expect(new Set(boxes.map((b) => b.size)).size).toBe(1);
  expect(new Set(boxes.map((b) => b.width)).size).toBe(1);

  await expect(page.getByRole("button", { name: "Personalizar" })).toHaveClass(/fp-btn--secondary/);

  // At the narrowest window (960 px, the floor) the three metrics never leave one alone.
  await page.setViewportSize({ width: 960, height: 800 });
  const tops = await page
    .getByTestId("month-stats")
    .locator(".fp-metric")
    .evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().top)));
  // Either all on one row or all on their own row: never two on a row and one alone.
  const rows = new Set(tops).size;
  expect([1, 3]).toContain(rows);
});

test("Ajustar saldo inicial has a visible label in the Contas list and in the register; advanced Contas keeps every row on one line", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await openLedger(page, {
    accounts: [
      { name: "Nubank", opening: 100000 },
      { name: "Cartão X", kind: "credit_card" },
    ],
  });
  await goTo(page, "Contas");
  await clickRowAction(accountRow(page, "Nubank").getByRole("button", { name: "Mais ações: Nubank", exact: true }));
  const adjust = page.getByRole("menuitem", { name: "Ajustar saldo inicial" });
  await expect(adjust).toContainText("Ajustar saldo inicial");
  await expect(adjust.locator("svg.lucide-scale")).toHaveCount(1);
  await expect(page.locator("svg.lucide-flag")).toHaveCount(0);

  await openRegister(page, "Nubank");
  await page.getByRole("button", { name: "Mais ações do extrato" }).click();
  await expect(page.getByRole("menuitem", { name: "Ajustar saldo inicial" }).locator("svg.lucide-scale")).toHaveCount(
    1,
  );
  await page.keyboard.press("Escape");

  await goTo(page, "Contas");
  await page.getByTestId("accounts-view").click();
  await page.getByLabel("Modo avançado").check();
  await page.keyboard.press("Escape");
  await expect(page.getByText("Patrimônio líquido")).toBeVisible();
  const rows = await page.locator("li.fp-acc").evaluateAll((els) =>
    els.map((el) => {
      const row = el.getBoundingClientRect();
      const edit = el.querySelector("button[aria-label^='Editar']")?.getBoundingClientRect();
      return {
        height: row.height,
        editMidY: edit ? edit.top + edit.height / 2 - row.top : 0,
        overflow: el.scrollWidth > el.clientWidth + 1,
      };
    }),
  );
  expect(rows.length).toBeGreaterThan(1);
  for (const r of rows) {
    expect(r.overflow).toBe(false);
    expect(r.height).toBeLessThan(50);
    expect(r.editMidY).toBeLessThan(r.height);
  }
});

test("the picker keeps delete in the row menu, centers the column and spaces its buttons", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("button", { name: "Excluir o perfil Pessoal" })).toHaveCount(0);
  const column = page.locator("main.picker > ul");
  const box = await column.boundingBox();
  const viewport = page.viewportSize()!;
  expect(box).not.toBeNull();
  const top = box!.y;
  const bottom = viewport.height - (box!.y + box!.height);
  expect(Math.abs(top - bottom)).toBeLessThan(viewport.height * 0.45);
  expect(top).toBeGreaterThan(60);

  // The ledger picker buttons do not touch each other.
  const buttons = page.locator("main.picker .actions button");
  await expect(buttons).toHaveCount(2);
  const [a, b] = await buttons.evaluateAll((els) => els.map((el) => el.getBoundingClientRect()));
  expect(b.left - a.right).toBeGreaterThanOrEqual(8);

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Excluir o perfil Pessoal" }).click();
  await expect(page.getByRole("dialog", { name: /Excluir/ })).toBeVisible();
});
