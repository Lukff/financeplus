import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

function day(offset: number): string {
  const d = new Date();
  d.setDate(d.getDate() + offset);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

async function openAvulsos(page: Page) {
  await goTo(page, "Planejar");
  await page.getByRole("tab", { name: "Avulsos" }).click();
}

const rows = (page: Page) => page.getByTestId("oneoff-row");

test("the empty tab invites a forecast, and Novo previsto opens the entry with Previsto on", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await openAvulsos(page);
  await expect(page.getByText("Nenhum previsto avulso")).toBeVisible();

  await page.getByRole("button", { name: "Novo previsto" }).click();
  const dialog = page.getByRole("dialog", { name: "Novo lançamento" });
  await expect(dialog.getByRole("switch", { name: /Previsto/ })).toBeChecked();
  await dialog.getByLabel("Quanto").fill("45000");
  await dialog.getByLabel("Descrição").fill("IPVA");
  await dialog.getByRole("button", { name: /^Salvar previsto/ }).click();

  await expect(rows(page)).toHaveCount(1);
  await expect(rows(page).first()).toContainText("IPVA");
  await expect(rows(page).first()).toContainText("Nubank");
  await expect(rows(page).first()).toContainText("−R$ 450,00");
});

test.describe("a party planned with a tag", () => {
  test.beforeEach(async ({ page }) => {
    await openLedger(page, {
      accounts: [{ name: "Nubank", opening: 1000000 }, { name: "Inter" }],
      tags: [{ name: "festa" }, { name: "viagem" }],
      entries: [
        { amount: 60000, description: "Sinal da decoração", tags: ["festa"], date: day(-7), forecast: true },
        {
          amount: 250000,
          description: "Buffet da festa",
          tags: ["festa"],
          date: day(8),
          forecast: true,
          amountState: "estimated",
        },
        {
          amount: 0,
          description: "Som e iluminação",
          tags: ["festa"],
          date: day(16),
          forecast: true,
          amountState: "unknown",
        },
        { amount: 99900, description: "Passagem", tags: ["viagem"], date: day(3), forecast: true },
        { kind: "transfer", amount: 30000, description: "Guardar", to: "Inter", date: day(4), forecast: true },
        { amount: 80000, description: "Convites", tags: ["festa"] },
      ],
    });
    await openAvulsos(page);
  });

  test("the overdue one comes first, then the next ones; estimates and unknown amounts say so", async ({ page }) => {
    await expect(rows(page)).toHaveCount(5);
    const overdue = page.getByTestId("oneoff-overdue");
    await expect(overdue).toContainText("1 atrasado");
    await expect(overdue).toContainText("Sinal da decoração");
    const buffet = rows(page).filter({ hasText: "Buffet da festa" });
    await expect(buffet).toContainText("estimado");
    await expect(buffet).toContainText("≈ −R$ 2.500,00");
    await expect(rows(page).filter({ hasText: "Som e iluminação" })).toContainText("Definir valor");
    await expect(page.getByTestId("oneoff-totals")).toHaveCount(0);
  });

  test("filtering by a tag shows its forecasts and what was already posted with it", async ({ page }) => {
    await page.getByRole("button", { name: "Tag", exact: true }).click();
    await page.getByRole("option", { name: "festa", exact: true }).click();

    await expect(rows(page)).toHaveCount(3);
    await expect(page.getByTestId("oneoff-planned")).toHaveText("−R$ 3.100,00");
    const totals = page.getByTestId("oneoff-totals");
    await expect(totals).toContainText("3 previstos · 1 ainda sem valor");
    await expect(page.getByTestId("oneoff-posted")).toHaveText("−R$ 800,00");
    await expect(totals).toContainText("1 lançamento");
  });

  test("confirming the overdue one posts it; discarding one removes it", async ({ page }) => {
    await page.getByRole("button", { name: "Marcar como realizado: Sinal da decoração" }).click();
    await page
      .getByRole("dialog", { name: "Marcar como realizado: Sinal da decoração" })
      .getByRole("button", { name: "Realizar" })
      .click();
    await expect(page.getByText("Lançamento realizado.")).toBeVisible();
    await expect(page.getByTestId("oneoff-overdue")).toHaveCount(0);
    await expect(rows(page)).toHaveCount(4);

    const passagem = rows(page).filter({ hasText: "Passagem" });
    await passagem.hover();
    await passagem.getByRole("button", { name: "Mais ações: Passagem" }).click();
    await expect(page.getByRole("menuitem", { name: "Pular esta" })).toHaveCount(0);
    await page.getByRole("menuitem", { name: "Descartar" }).click();
    await page
      .getByRole("dialog", { name: "Descartar “Passagem”?" })
      .getByRole("button", { name: "Descartar" })
      .click();
    await expect(page.getByText("Previsto descartado.")).toBeVisible();
    await expect(rows(page)).toHaveCount(3);
  });
});
