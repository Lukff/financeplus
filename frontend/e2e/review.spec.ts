import { expect, test, type Locator, type Page } from "@playwright/test";
import { ACCOUNT, goTo, openLedger, review, openFilters } from "./helpers";

// The "A revisar" list (M2-S9) on the mock bindings. The account sample is imported into Nubank
// with a few tags, then into Reserva, where the history pre-fills the tolls and only offers
// Ana's tag (a single example, so a low suggestion that stays unresolved).

const importButton = (page: Page) => page.getByRole("button", { name: /^Importar \d+ lançamentos?$/ });
const importRows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const TOLL = "EXEMPLO PEDAGIO";
const ANA = "ANA EXEMPLO COSTA";

/** Sets the line's tags to one tag in the import review, creating it when asked. */
async function pickTag(page: Page, row: Locator, category: string, opts: { create?: boolean } = {}) {
  await row.getByRole("button", { name: /^Mudar as tags de/ }).click();
  await row.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill(category);
  if (opts.create) await page.getByRole("option", { name: `Criar “${category}”` }).click();
  else await page.getByRole("option", { name: category, exact: true }).click();
  const done = row.getByRole("button", { name: "Pronto" });
  if (await done.isVisible()) await done.click();
}

/** Two imports of the same statement: Nubank with the tolls and Ana tagged, Reserva with nothing chosen. */
async function setUp(page: Page) {
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Reserva" }] });

  await review(page, ACCOUNT, "Nubank");
  const tolls = importRows(page).filter({ hasText: TOLL });
  await pickTag(page, tolls.nth(0), "Transporte", { create: true });
  await pickTag(page, tolls.nth(1), "Transporte");
  await pickTag(page, tolls.nth(2), "Transporte");
  await pickTag(page, importRows(page).filter({ hasText: ANA }), "Presentes", { create: true });
  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  await review(page, ACCOUNT, "Reserva");
  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Reserva" })).toBeVisible();
}

const rows = (page: Page) => page.getByRole("region", { name: "Lançamentos para revisar" }).getByRole("row").filter({ has: page.getByRole("checkbox") });
const headerCount = (page: Page) => page.getByTestId("review-count");

test("Início links to the list, which shows what is left and accepts a suggestion with a rule offer", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  // Nothing to review: the strip is not shown.
  await goTo(page, "Início");
  await expect(page.getByTestId("net-worth")).toBeVisible();
  await expect(page.getByTestId("home-queue-strip")).toHaveCount(0);
  await goTo(page, "Importar");
  await expect(page.getByRole("tab", { name: "A revisar" })).toBeVisible();
  await page.getByRole("tab", { name: "A revisar" }).click();
  await expect(page.getByText("Nada para revisar")).toBeVisible();

  await setUp(page);

  // 22 lines into Nubank (4 tagged) and 22 into Reserva (the 3 tolls pre-filled).
  await goTo(page, "Início");
  const strip = page.getByTestId("home-queue-strip");
  await expect(strip).toContainText("37 lançamentos estão esperando tags");
  await strip.getByRole("link", { name: "Revisar agora" }).click();
  await expect(page).toHaveURL(/#\/importar\?aba=revisar$/);
  await expect(page.getByRole("tab", { name: "A revisar (37)" })).toHaveAttribute("aria-selected", "true");
  await expect(headerCount(page)).toHaveText("37 lançamentos para revisar");
  await expect(rows(page)).toHaveCount(37);

  // Newest first.
  const dates = (await rows(page).locator("span.fp-tnum").allTextContents()).map((d) => d.split("/").reverse().join("-"));
  expect(dates).toEqual([...dates].sort().reverse());

  // Ana's low suggestion from the import is offered next to the line; the rest have none.
  const suggestions = page.getByTestId("suggestion");
  await expect(suggestions).toHaveCount(1);
  const ana = rows(page).filter({ has: suggestions });
  await expect(ana).toContainText("ANA EXEMPLO COSTA");
  await expect(suggestions).toContainText("Presentes");
  await expect(suggestions).toContainText("Sugerida quando o lançamento foi importado");

  // Accepting it tags the line, takes it out of the list and offers a rule.
  await suggestions.getByRole("button", { name: /^Usar a tag sugerida Presentes/ }).click();
  await expect(page.getByText("1 lançamento com tags")).toBeVisible();
  await expect(headerCount(page)).toHaveText("36 lançamentos para revisar");
  await expect(page.getByRole("tab", { name: "A revisar (36)" })).toBeVisible();
  const offer = page.getByTestId("rule-offer");
  await expect(offer).toContainText("Sempre colocar Presentes em “Ana Exemplo Costa”?");
  await offer.getByRole("button", { name: "Criar regra" }).click();
  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await expect(dialog.getByLabel("Nome")).toHaveValue("Ana Exemplo Costa");
  await expect(dialog.getByLabel("Texto", { exact: true })).toHaveValue("Ana Exemplo Costa");
  await expect(dialog).toContainText("Presentes");
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByTestId("rule-offer")).toHaveCount(0);

  // The count on Início follows.
  await goTo(page, "Início");
  await expect(page.getByTestId("home-queue-strip")).toContainText("36 lançamentos estão esperando tags");
});

test("tags are picked for one row and the offer can be dismissed; several tags are added to one row at once", async ({ page }) => {
  await setUp(page);
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: /^A revisar/ }).click();
  await expect(rows(page)).toHaveCount(37);

  const target = rows(page).filter({ hasText: "João Exemplo Pereira" }).or(rows(page).filter({ hasText: "JOAO EXEMPLO PEREIRA" })).first();
  const description = (await target.locator(".dtext").textContent()) ?? "";
  const similar = rows(page).filter({ hasText: description });
  const before = await similar.count();
  await target.getByRole("button", { name: /^Adicionar tags a/ }).click();
  await target.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Amigos");
  await page.getByRole("option", { name: "Criar “Amigos”" }).click();
  await target.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByText("1 lançamento com tags")).toBeVisible();
  await expect(headerCount(page)).toHaveText("36 lançamentos para revisar");
  await expect(page.getByTestId("rule-offer")).toContainText("Sempre colocar Amigos em");
  await page.getByTestId("rule-offer").getByRole("button", { name: "Agora não" }).click();
  await expect(page.getByTestId("rule-offer")).toHaveCount(0);
  await expect(similar).toHaveCount(before - 1);

  // The line shows up tagged in the register of its account (one of the two imports).
  let found = 0;
  for (const name of ["Nubank", "Reserva"]) {
    await goTo(page, "Contas");
    await page.getByRole("link", { name: `Abrir o extrato de ${name}`, exact: true }).click();
    await expect(page.getByRole("heading", { name: `Extrato de ${name}` })).toBeVisible();
    found += await page.getByRole("row").filter({ hasText: "Amigos" }).count();
  }
  expect(found).toBe(1);

  // Several tags are added to one row of the review list at once.
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: /^A revisar/ }).click();
  await expect(rows(page)).toHaveCount(36);

  const target2 = rows(page).first();
  const description2 = (await target2.locator(".dtext").textContent()) ?? "";
  await target2.getByRole("button", { name: /^Adicionar tags a/ }).click();
  await target2.getByRole("button", { name: "Tags", exact: true }).click();
  // "Transporte" and "Presentes" exist from the imports (separate trees); pick one, see the other still open.
  await page.getByRole("option", { name: "Transporte", exact: true }).click();
  await page.getByRole("option", { name: "Presentes", exact: true }).click();
  await expect(target2.locator(".fp-chip", { hasText: "Transporte" })).toBeVisible();
  await expect(target2.locator(".fp-chip", { hasText: "Presentes" })).toBeVisible();
  await page.keyboard.press("Escape");
  await target2.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByText("1 lançamento com tags").last()).toBeVisible();
  await expect(headerCount(page)).toHaveText("35 lançamentos para revisar");
  await page.getByTestId("rule-offer").getByRole("button", { name: "Agora não" }).click();

  // Both tags landed on the transaction.
  let found2 = 0;
  for (const name of ["Nubank", "Reserva"]) {
    await goTo(page, "Contas");
    await page.getByRole("link", { name: `Abrir o extrato de ${name}`, exact: true }).click();
    await expect(page.getByRole("heading", { name: `Extrato de ${name}` })).toBeVisible();
    // The register shows the first tag and "+1"; both names are in the row text plus the "+1" title.
    const registerRows = page.getByRole("row").filter({ hasText: description2 }).filter({ has: page.getByTestId("tags-more") });
    const row = registerRows.filter({ hasText: /Transporte|Presentes/ }).filter({
      has: page.locator('[data-testid="tags-more"][title*="Transporte"], [data-testid="tags-more"][title*="Presentes"]'),
    });
    found2 += await row.count();
  }
  expect(found2).toBe(1);
});

test("filters by account, import and period; batch actions use the suggestions and add tags", async ({ page }) => {
  await setUp(page);
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: /^A revisar/ }).click();
  await expect(headerCount(page)).toHaveText("37 lançamentos para revisar");

  // By account: Nubank has 18 left, Reserva 19.
  await openFilters(page);
  await page.getByLabel("Conta", { exact: true }).selectOption({ label: "Reserva" });
  await expect(headerCount(page)).toHaveText("19 lançamentos para revisar");
  await expect(page.getByTestId("review-count-of")).toHaveText("19 de 37 (com os filtros)");
  await page.getByLabel("Conta", { exact: true }).selectOption({ label: "Nubank" });
  await expect(headerCount(page)).toHaveText("18 lançamentos para revisar");
  await expect(page.getByTestId("suggestion")).toHaveCount(0);

  // By import: the second one (Reserva) is the newest in the list.
  await openFilters(page);
  await page.getByLabel("Conta", { exact: true }).selectOption({ label: "Todas as contas" });
  const batches = page.getByLabel("Importação", { exact: true });
  const options = await batches.locator("option").allTextContents();
  expect(options.length).toBe(3); // all + two imports
  await batches.selectOption({ index: 1 });
  await expect(headerCount(page)).not.toHaveText("37 lançamentos para revisar");
  const filtered = await headerCount(page).textContent();
  expect(["18 lançamentos para revisar", "19 lançamentos para revisar"]).toContain(filtered);
  await page.getByRole("button", { name: "Limpar filtros" }).click();
  await expect(headerCount(page)).toHaveText("37 lançamentos para revisar");

  // By period: a window before every line shows nothing.
  await page.getByLabel("Até", { exact: true }).fill("2000-01-01");
  await expect(page.getByText("Nenhum lançamento com esses filtros")).toBeVisible();
  await page.getByRole("button", { name: "Limpar filtros" }).first().click();
  await expect(rows(page)).toHaveCount(37);

  // Batch: select everything (Ctrl+A), use the one suggestion there is, then give two lines tags.
  await rows(page).first().focus();
  await page.keyboard.press("Control+a");
  await expect(page.getByTestId("batch-count")).toHaveText("37 lançamentos selecionados");
  await page.getByRole("button", { name: "Usar as sugestões (1)" }).click();
  await expect(page.getByText("1 lançamento com tags")).toBeVisible();
  await expect(headerCount(page)).toHaveText("36 lançamentos para revisar");
  await expect(page.getByTestId("batch-count")).toHaveText("36 lançamentos selecionados");
  await page.getByTestId("rule-offer").getByRole("button", { name: "Agora não" }).click();

  await page.getByRole("button", { name: "Limpar seleção" }).click();
  await rows(page).nth(0).getByRole("checkbox").check();
  await rows(page).nth(1).getByRole("checkbox").check();
  await expect(page.getByTestId("batch-count")).toHaveText("2 lançamentos selecionados");
  await page.getByRole("region", { name: "Lançamentos selecionados" }).getByRole("button", { name: "Adicionar tags" }).click();
  const dialog = page.getByRole("dialog", { name: "Adicionar tags a 2 lançamentos" });
  await dialog.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Transporte");
  await page.getByRole("option", { name: "Transporte", exact: true }).click();
  await page.keyboard.press("Escape"); // closes the list, which covers the dialog's buttons
  await dialog.getByRole("button", { name: "Aplicar" }).click();
  await expect(page.getByText("2 lançamentos com tags")).toBeVisible();
  await expect(headerCount(page)).toHaveText("34 lançamentos para revisar");
  await expect(page.getByRole("tab", { name: "A revisar (34)" })).toBeVisible();
});
