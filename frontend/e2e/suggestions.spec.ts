import { expect, test, type Locator, type Page } from "@playwright/test";
import { ACCOUNT, goTo, openLedger, openRegister, registerRow, review } from "./helpers";

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const rowOf = (page: Page, text: string | RegExp) => rows(page).filter({ hasText: text });
const importButton = (page: Page) =>
  page.getByRole("button", { name: /^Importar \d+ lançamentos?$|^Importar 1 lançamento$/ });
const TOLL = "EXEMPLO PEDAGIO";
const ANA = "ANA EXEMPLO COSTA";
const JOAO = "JOAO EXEMPLO PEREIRA";

async function pickTag(page: Page, row: Locator, category: string, opts: { create?: boolean } = {}) {
  await row.getByRole("button", { name: /^Mudar as tags de/ }).click();
  await row.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill(category);
  if (opts.create) await page.getByRole("option", { name: `Criar “${category}”` }).click();
  else await page.getByRole("option", { name: category, exact: true }).click();
  const done = row.getByRole("button", { name: "Pronto" });
  if (await done.isVisible()) await done.click();
}

test("the history suggests tags, a low one is accepted and a rule is created from it", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Reserva" }] });

  // "Agora não" suppresses the rule offer for the same description in this review.
  await review(page, ACCOUNT, "Nubank");
  await expect(page.getByTestId("suggestion")).toHaveCount(0);
  await expect(page.getByTestId("tags-suggested")).toHaveCount(0);
  const tolls = rowOf(page, TOLL);
  await expect(tolls).toHaveCount(3);
  await pickTag(page, tolls.nth(0), "Transporte", { create: true });
  const offer = tolls.nth(0).getByTestId("rule-offer");
  await expect(offer).toContainText("Sempre colocar Transporte em “Exemplo Pedagio S.A*Atm Tmob”?");
  await offer.getByRole("button", { name: "Agora não" }).click();
  await expect(page.getByTestId("rule-offer")).toHaveCount(0);
  await pickTag(page, tolls.nth(1), "Transporte");
  await pickTag(page, tolls.nth(2), "Transporte");
  await expect(page.getByTestId("rule-offer")).toHaveCount(0);
  await pickTag(page, rowOf(page, ANA), "Presentes", { create: true });
  await expect(rowOf(page, ANA).getByTestId("rule-offer")).toBeVisible();
  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  // Tolls meet high-confidence threshold (3/3); Ana has a single example (low-confidence offer only).
  await review(page, ACCOUNT, "Reserva");
  for (const row of await rowOf(page, TOLL).all()) {
    await expect(row.getByTestId("tags")).toContainText("Transporte");
    await expect(row.getByTestId("tags-suggested")).toHaveText("Sugerida");
    await expect(row.getByTestId("tags-suggested")).toHaveAttribute(
      "title",
      "3 de 3 lançamentos deste favorecido tiveram esta tag",
    );
  }
  const ana = rowOf(page, ANA);
  await expect(ana.getByTestId("tags-none")).toBeVisible();
  const suggestion = ana.getByTestId("suggestion");
  await expect(suggestion).toContainText("Presentes");
  await expect(suggestion).toContainText("O único lançamento deste favorecido teve esta tag");
  await expect(page.getByTestId("suggestion")).toHaveCount(1);

  await suggestion
    .getByRole("button", {
      name: /^Usar a tag sugerida Presentes em Transferência enviada pelo Pix - ANA EXEMPLO COSTA/,
    })
    .click();
  await expect(ana.getByTestId("suggestion")).toHaveCount(0);
  await expect(ana.getByTestId("tags")).toContainText("Presentes");
  await ana.getByTestId("rule-offer").getByRole("button", { name: "Criar regra" }).click();
  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await expect(dialog.getByLabel("Nome")).toHaveValue("Ana Exemplo Costa");
  await expect(dialog.getByLabel("Texto", { exact: true })).toHaveValue("Ana Exemplo Costa");
  await expect(dialog).toContainText("Presentes");
  await dialog.getByLabel("Nome").fill("Presentes da Ana");
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Regra criada")).toBeVisible();
  await expect(ana.getByTestId("rule-offer")).toHaveCount(0);

  // Changing payee re-runs history suggestions for the line.
  const joao = rowOf(page, JOAO).first();
  await expect(joao.getByTestId("suggestion")).toHaveCount(0);
  await joao.getByRole("button", { name: /^Alterar o favorecido/ }).click();
  await joao.getByRole("combobox", { name: "Favorecido" }).fill("Ana Exemplo");
  await page.getByRole("option", { name: "Ana Exemplo Costa" }).click();
  await joao.getByRole("button", { name: "Pronto" }).click();
  await expect(joao.getByTestId("suggestion")).toContainText("Presentes");

  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Reserva" })).toBeVisible();
  await openRegister(page, "Reserva");
  await expect(registerRow(page, TOLL).filter({ hasText: "Transporte" })).toHaveCount(3);
  await expect(registerRow(page, ANA).filter({ hasText: "Presentes" })).toHaveCount(1);

  await goTo(page, "Regras");
  await expect(page.getByTestId("rules").getByTestId("rule-name")).toHaveText(["Presentes da Ana"]);
});
