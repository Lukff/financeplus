import { expect, test } from "@playwright/test";
import { accountRow, createCard, createChecking, goTo, openLedger, pickFromRowMenu } from "./helpers";

// Seven UI fixes seen in the real app: advanced Contas, native select options, "a pagar" caption,
// chart hover outline, report filter alignment, centered page, ledger picker gap.

test("Contas in advanced mode keeps every row on one line, the edit button included", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await createCard(page, "Cartão X");
  await goTo(page, "Contas");
  await page.getByLabel("Modo avançado").check();
  await expect(page.getByText("Patrimônio líquido")).toBeVisible();

  const rows = await page.locator("li.fp-acc").evaluateAll((els) =>
    els.map((el) => {
      const row = el.getBoundingClientRect();
      const edit = el.querySelector("button[aria-label^='Editar']")?.getBoundingClientRect();
      return { height: row.height, editMidY: edit ? edit.top + edit.height / 2 - row.top : 0, overflow: el.scrollWidth > el.clientWidth + 1 };
    }),
  );
  expect(rows.length).toBeGreaterThan(1);
  for (const r of rows) {
    expect(r.overflow).toBe(false);
    expect(r.height).toBeLessThan(50);
    expect(r.editMidY).toBeLessThan(r.height);
  }
});

test('"a pagar" sits right next to the amount on a card row', async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Itaú", "10000");
  await createCard(page, "Visa");
  await goTo(page, "Contas");
  await pickFromRowMenu(page, accountRow(page, "Visa"), "Visa", "Ajustar saldo inicial");
  const dialog = page.getByRole("dialog", { name: "Saldo inicial de “Visa”" });
  await dialog.getByLabel("Quanto você devia nela?").fill("80000");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  const note = accountRow(page, "Visa").locator(".note");
  await expect(note).toHaveText("a pagar");
  const gap = await note.evaluate((el) => {
    const amount = el.parentElement!.querySelector(".amount")!.getBoundingClientRect();
    return amount.left - el.getBoundingClientRect().right;
  });
  expect(gap).toBeGreaterThanOrEqual(0);
  expect(gap).toBeLessThan(16);
});

test("native select options are readable in both themes", async ({ page }) => {
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await openLedger(page);
    await goTo(page, "Relatórios");
    const colors = await page.locator("select").first().evaluate((select) => {
      const option = select.querySelector("option")!;
      const cs = getComputedStyle(option);
      return { bg: cs.backgroundColor, fg: cs.color, scheme: getComputedStyle(document.documentElement).colorScheme };
    });
    expect(colors.bg, scheme).not.toBe("rgba(0, 0, 0, 0)");
    expect(colors.bg, scheme).not.toBe(colors.fg);
    expect(colors.scheme).toBe(scheme);
    await page.goto("about:blank");
  }
});

test("report filter labels share one line and the controls share another", async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 900 });
  await openLedger(page);
  await goTo(page, "Relatórios");
  const bar = page.getByTestId("report-filters");
  await expect(bar).toBeVisible();
  const tops = await bar.locator(".fp-label").evaluateAll((els) =>
    els.filter((el) => (el as HTMLElement).offsetParent && el.getAttribute("aria-hidden") !== "true").map((el) => Math.round(el.getBoundingClientRect().top)),
  );
  expect(tops.length).toBeGreaterThan(2);
  expect(new Set(tops).size).toBe(1);
  const controls = await bar.locator(".fp-control, summary").evaluateAll((els) =>
    els.filter((el) => !el.closest(".fp-popover")).map((el) => Math.round(el.getBoundingClientRect().top)),
  );
  expect(new Set(controls).size).toBe(1);
});

test("the ledger picker buttons do not touch each other", async ({ page }) => {
  await page.goto("/");
  const buttons = page.locator("main.picker .actions button");
  await expect(buttons).toHaveCount(2);
  const [a, b] = await buttons.evaluateAll((els) => els.map((el) => el.getBoundingClientRect()));
  expect(b.left - a.right).toBeGreaterThanOrEqual(8);
});
