import { expect, test } from "@playwright/test";
import { accountRow, goTo, openLedger, pickFromRowMenu } from "./helpers";

// UI fixes seen in the real app: "a pagar" caption and native select options. (The advanced Contas
// rows and the picker gap live in consistency.spec.ts, the report filter alignment in reports.spec.ts.)

test('"a pagar" sits right next to the amount on a card row, all on the name line at 1440x900', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openLedger(page, { accounts: [{ name: "Itaú", opening: 10000 }, { name: "Visa", kind: "credit_card" }] });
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

  // One line: the caption and the amount sit at the height of the name, and the row stays short.
  const row = accountRow(page, "Visa");
  const mid = async (loc: ReturnType<typeof row.locator>) => {
    const b = (await loc.boundingBox())!;
    return b.y + b.height / 2;
  };
  const name = await mid(row.getByRole("link", { name: /^Abrir/ }));
  expect(Math.abs((await mid(note)) - name)).toBeLessThan(4);
  expect(Math.abs((await mid(row.locator(".amount"))) - name)).toBeLessThan(4);
  expect((await row.boundingBox())!.height).toBeLessThan(50);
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
