import { expect, test, type Page } from "@playwright/test";
import { accountRow, goTo, openLedger, openRegister } from "./helpers";

function day(offset: number): string {
  const d = new Date();
  d.setDate(d.getDate() + offset);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

test.beforeEach(async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 1000000 }],
    tags: [{ name: "festa" }],
    entries: [
      { amount: 60000, description: "Sinal da decoração", tags: ["festa"], date: day(-5), forecast: true },
      {
        amount: 0,
        description: "Som e iluminação",
        tags: ["festa"],
        date: day(10),
        forecast: true,
        amountState: "unknown",
      },
    ],
  });
});

const upcomingRows = (page: Page) => page.getByTestId("upcoming-row");

test("Home shows the overdue one-off and the one without an amount; Resolver leads to Avulsos", async ({ page }) => {
  await goTo(page, "Início");
  const card = page.getByTestId("home-card-upcoming");
  const overdue = card.getByTestId("home-overdue-block");
  await expect(overdue).toContainText("1 conta atrasada");
  await expect(overdue).toContainText("Sinal da decoração");
  await expect(card.getByTestId("home-upcoming-row").filter({ hasText: "Som e iluminação" })).toContainText(
    "valor a definir",
  );

  await overdue.getByRole("link", { name: "Resolver" }).click();
  await expect(page.getByRole("tab", { name: "Avulsos" })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByTestId("oneoff-overdue")).toContainText("Sinal da decoração");
});

test("the register marks it Atrasado and confirms it from the row", async ({ page }) => {
  await openRegister(page, "Nubank");
  const row = upcomingRows(page).filter({ hasText: "Sinal da decoração" });
  await expect(row).toContainText("Atrasado");
  await row.getByRole("button", { name: "Marcar como realizado: Sinal da decoração" }).click();
  await page
    .getByRole("dialog", { name: "Marcar como realizado: Sinal da decoração" })
    .getByRole("button", { name: "Realizar" })
    .click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();
  await expect(upcomingRows(page).filter({ hasText: "Sinal da decoração" })).toHaveCount(0);
  await goTo(page, "Contas");
  await expect(accountRow(page, "Nubank")).toContainText("R$ 9.400,00");
});

test("the register discards it from the row menu", async ({ page }) => {
  await openRegister(page, "Nubank");
  const row = upcomingRows(page).filter({ hasText: "Sinal da decoração" });
  await row.hover();
  await row.getByRole("button", { name: "Mais ações: Sinal da decoração" }).click();
  await page.getByRole("menuitem", { name: "Descartar" }).click();
  await page
    .getByRole("dialog", { name: "Descartar “Sinal da decoração”?" })
    .getByRole("button", { name: "Descartar" })
    .click();
  await expect(page.getByText("Previsto descartado.")).toBeVisible();
  await expect(upcomingRows(page).filter({ hasText: "Sinal da decoração" })).toHaveCount(0);
});

test("editing it keeps it a forecast: date, amount kind, tags", async ({ page }) => {
  await openRegister(page, "Nubank");
  const row = upcomingRows(page).filter({ hasText: "Som e iluminação" });
  await row.hover();
  await row.getByRole("button", { name: "Editar previsto: Som e iluminação" }).click();

  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await expect(dialog.getByRole("switch", { name: /Previsto/ })).toBeChecked();
  await expect(dialog.getByRole("button", { name: "ainda não sei" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByText("festa")).toBeVisible();
  await dialog.getByRole("button", { name: "uma estimativa" }).click();
  await dialog.getByLabel("Quanto (estimado)").fill("150000");
  await dialog.getByRole("button", { name: /^Em 1 mês/ }).click();
  await dialog.getByRole("button", { name: /^Salvar previsto/ }).click();

  await expect(page.getByText("Lançamento atualizado")).toBeVisible();
  const edited = upcomingRows(page).filter({ hasText: "Som e iluminação" });
  await expect(edited).toContainText("~");
  await expect(edited).toContainText("1.500,00");
  await goTo(page, "Contas");
  await expect(accountRow(page, "Nubank")).toContainText("R$ 10.000,00");
});

test("turning Previsto off while editing posts it", async ({ page }) => {
  await openRegister(page, "Nubank");
  const row = upcomingRows(page).filter({ hasText: "Sinal da decoração" });
  await row.hover();
  await row.getByRole("button", { name: "Editar previsto: Sinal da decoração" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await dialog.getByRole("switch", { name: /Previsto/ }).uncheck();
  await dialog.getByRole("button", { name: /^Hoje/ }).click();
  await dialog.getByRole("button", { name: /^Salvar/ }).click();

  await expect(upcomingRows(page).filter({ hasText: "Sinal da decoração" })).toHaveCount(0);
  await goTo(page, "Contas");
  await expect(accountRow(page, "Nubank")).toContainText("R$ 9.400,00");
});
