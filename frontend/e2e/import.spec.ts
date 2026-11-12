import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, CARD, createCard, createChecking, dropFile, goTo, openLedger, registerRow, review, sample } from "./helpers";

// The Importar screen on the mock bindings, with the synthetic Nubank OFX samples of
// testdata/importers/ofx: the account file has 22 lines, the card file 43 (one of them, the
// payment of the statement, is also in the account file under the same FITID).

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const confirm = (page: Page, label: string | RegExp) => page.getByRole("button", { name: label });

test("imports the account sample, goes to the register of the batch and does not repeat it", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await goTo(page, "Importar");

  // The Histórico tab starts empty; the flow survives a visit to it (Regras moved to Organizar, UX1-S14).
  await expect(page.getByRole("tab", { name: "Importar" })).toHaveAttribute("aria-selected", "true");
  await page.getByRole("tab", { name: "Histórico" }).click();
  await expect(page.getByText("Nenhuma importação ainda")).toBeVisible();
  await goTo(page, "Regras");
  await expect(page.getByText("Nenhuma regra ainda")).toBeVisible();
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: "Importar" }).click();

  await review(page, ACCOUNT, "Nubank");
  await expect(page.getByTestId("sum-create")).toHaveText("22");
  await expect(page.getByTestId("sum-in")).toContainText("13.776,05");
  await expect(page.getByTestId("sum-out")).toContainText("13.128,65");
  await expect(page.getByTestId("sum-out")).toContainText("−"); // U+2212, never a hyphen
  // The statement balance is compared with the book and only informs.
  await expect(page.getByTestId("balance-check")).toContainText("R$ 587,16");
  await expect(rows(page)).toHaveCount(22);
  await expect(page.locator('[data-status="new"]')).toHaveCount(22);
  await expect(confirm(page, "Importar 22 lançamentos")).toBeEnabled();

  // Lines are listed newest first whatever the order of the file.
  const dates = (await page.locator(".list [role=row][data-position] span.fp-tnum").allTextContents()).map((d) => d.split("/").reverse().join("-"));
  expect(dates).toEqual([...dates].sort().reverse());

  await confirm(page, "Importar 22 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();
  await expect(page.getByText("22 lançamentos importados")).toBeVisible();
  await expect(page.getByTestId("import-filter")).toBeVisible();
  await expect(page.getByText("22 lançamentos", { exact: true })).toBeVisible();
  // The toast links to the history tab.
  await page.getByRole("button", { name: "Ver histórico" }).click();
  await expect(page.getByRole("tab", { name: "Histórico" })).toHaveAttribute("aria-selected", "true");

  // The same file again: everything is a duplicate, locked and left out, so nothing can be imported.
  await page.getByRole("tab", { name: "Importar" }).click();
  await review(page, ACCOUNT, "Nubank");
  await expect(page.getByTestId("same-file")).toBeVisible();
  await expect(page.getByTestId("sum-create")).toHaveText("0");
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(22);
  for (const box of await rows(page).getByRole("checkbox").all()) {
    await expect(box).toBeDisabled();
    await expect(box).not.toBeChecked();
  }
  await expect(confirm(page, "Nada para importar")).toBeDisabled();
  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByTestId("dropzone")).toBeVisible();
});

test("a card file: the payment already imported can be linked as a transfer instead of duplicated", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createCard(page, "Nubank cartão");

  await review(page, ACCOUNT, "Nubank");
  await confirm(page, "Importar 22 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  // The card file is a card statement: a bank account is listed apart, behind a confirmation.
  await goTo(page, "Importar");
  await dropFile(page, CARD, sample(CARD));
  await expect(page.getByTestId("file-name")).toHaveText(CARD);
  const select = page.getByLabel("Em qual conta entra?");
  await select.selectOption({ label: "Nubank" });
  await expect(page.getByText("mas a conta escolhida é de outro tipo")).toBeVisible();
  await expect(page.getByRole("button", { name: "Revisar lançamentos" })).toBeDisabled();
  await select.selectOption({ label: "Nubank cartão" });
  await expect(page.getByText("mas a conta escolhida é de outro tipo")).toBeHidden();
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();

  await expect(page.getByTestId("sum-create")).toHaveText("43");
  await expect(page.locator('[data-status="transfer_pair"]')).toHaveCount(1);
  await expect(page.locator('[data-status="new"]')).toHaveCount(42);
  await expect(page.getByRole("tab", { name: /Pagamentos já importados/ })).toContainText("1");

  const pair = page.locator('[data-status="transfer_pair"]');
  await expect(pair).toContainText("Pagamento já importado");
  await expect(pair).toContainText("Nubank");
  await pair.getByRole("button", { name: "Vincular como transferência" }).click();
  await expect(pair.getByRole("button", { name: "Não vincular" })).toBeVisible();
  await expect(pair).toContainText("Vira transferência");
  await expect(page.getByTestId("sum-create")).toHaveText("42");
  await expect(page.getByTestId("sum-linked")).toContainText("1 pagamento");
  await expect(page.getByTestId("sum-in")).toContainText("98,36");

  await confirm(page, "Importar 43 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank cartão" })).toBeVisible();
  await expect(page.getByText("43 lançamentos importados")).toBeVisible();
  // The linked payment belongs to the first batch; the card batch shows the 42 it created.
  await expect(page.getByText("42 lançamentos", { exact: true })).toBeVisible();

  // The bank register still has 22 lines: the payment became a transfer, nothing was duplicated.
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByText("22 lançamentos", { exact: true })).toBeVisible();
  await expect(registerRow(page, "Pagamento de fatura").first()).toContainText("Nubank cartão");
});

test("without linking, the payment is simply created and the user can leave lines out", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createCard(page, "Nubank cartão");
  await review(page, ACCOUNT, "Nubank");
  await confirm(page, "Importar 22 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  await review(page, CARD, "Nubank cartão");
  // Leave the first line out by its checkbox, then import: 42 transactions.
  await rows(page).first().getByRole("checkbox", { name: /^Incluir/ }).uncheck();
  await expect(page.getByTestId("sum-create")).toHaveText("42");
  await confirm(page, "Importar 42 lançamentos").click();
  await expect(page.getByText("42 lançamentos importados")).toBeVisible();
});

test("selecting rows shows their total, and select all / none work on the new lines", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await review(page, ACCOUNT, "Nubank");

  await page.getByRole("button", { name: "Desmarcar todas as novas" }).click();
  await expect(page.getByTestId("sum-create")).toHaveText("0");
  await expect(confirm(page, "Nada para importar")).toBeDisabled();
  await page.getByRole("button", { name: "Marcar todas as novas", exact: true }).click();
  await expect(page.getByTestId("sum-create")).toHaveText("22");

  // Click selects, shift extends, the bar totals the selection, and it acts on the selected lines.
  const first = rows(page).nth(0);
  const third = rows(page).nth(2);
  const amounts = async (...rowsToSum: ReturnType<typeof rows>[]) => {
    let sum = 0;
    for (const r of rowsToSum) {
      const text = (await r.locator(".fp-amount").innerText()).replace("−", "-").replace("+", "").replace(/\./g, "").replace(",", ".");
      sum += Math.round(parseFloat(text) * 100);
    }
    return sum;
  };
  await first.locator(".fp-tnum").click();
  await third.locator(".fp-tnum").click({ modifiers: ["Shift"] });
  await expect(page.getByTestId("batch-count")).toHaveText("3 linhas selecionadas");
  const total = await amounts(rows(page).nth(0), rows(page).nth(1), rows(page).nth(2));
  const shown = (await page.getByTestId("batch-total").innerText()).replace("−", "-").replace("R$", "").replace(/\s/g, "").replace(/\./g, "").replace(",", ".");
  expect(Math.round(parseFloat(shown) * 100)).toBe(total);

  await page.getByRole("button", { name: "Deixar de fora" }).click();
  await expect(page.getByTestId("sum-create")).toHaveText("19");
  await rows(page).nth(0).focus();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("batch-count")).toBeHidden();

  // Keyboard: Space selects the focused row, Ctrl+A selects every line shown.
  await rows(page).nth(5).focus();
  await page.keyboard.press("Space");
  await expect(page.getByTestId("batch-count")).toHaveText("1 linha selecionada");
  await page.keyboard.press("Control+a");
  await expect(page.getByTestId("batch-count")).toHaveText("22 linhas selecionadas");

  // Filtering by status keeps the lines of that status only.
  await page.getByRole("tab", { name: /^Novas/ }).click();
  await expect(rows(page)).toHaveCount(22);
  await expect(page.getByRole("tab", { name: /^Duplicadas/ })).toHaveCount(0);
});

test("possible duplicates of manual entries start left out and can be forced in", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  // The first line of the file is a credit of 3,21 on 02/03/2026; a manual income of 3,21 a day later looks like it.
  await page.keyboard.press("r");
  const entry = page.getByRole("dialog", { name: "Novo lançamento" });
  await entry.getByLabel("Quanto").fill("321");
  await entry.getByLabel("Descrição").fill("Rendimento");
  await entry.getByRole("button", { name: "Outra data" }).click();
  await entry.getByLabel("Escolha a data").fill("2026-03-03");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await review(page, ACCOUNT, "Nubank");
  const possible = page.locator('[data-status="possible_duplicate"]');
  await expect(possible).toHaveCount(1);
  await expect(possible).toContainText("Possível duplicada");
  await expect(possible.getByRole("checkbox")).not.toBeChecked();
  await expect(page.getByTestId("sum-create")).toHaveText("21");
  await possible.getByRole("checkbox").check();
  await expect(page.getByTestId("sum-create")).toHaveText("22");
  await confirm(page, "Importar 22 lançamentos").click();
  await expect(page.getByText("22 lançamentos importados")).toBeVisible();
});

test("cancelling mid-way writes nothing and starts over", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await goTo(page, "Importar");
  await dropFile(page, ACCOUNT, sample(ACCOUNT));
  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByTestId("dropzone")).toBeVisible();

  await review(page, ACCOUNT, "Nubank");
  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByTestId("dropzone")).toBeVisible();

  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByText("Nenhum lançamento nesta conta")).toBeVisible();
});

test("the file chosen in the native dialog is read like a dropped one", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await goTo(page, "Importar");

  // Cancelled dialog: nothing happens.
  await page.getByRole("button", { name: "Escolher arquivo" }).click();
  await expect(page.getByTestId("dropzone")).toBeVisible();

  // The mock bindings read the "dialog" result from a hook the test sets.
  await page.evaluate((data) => {
    (window as unknown as { __mockPickedFile: unknown }).__mockPickedFile = { chosen: true, name: "conta.ofx", data };
  }, sample(ACCOUNT).toString("base64"));
  await page.getByRole("button", { name: "Escolher arquivo" }).click();
  await expect(page.getByTestId("file-name")).toHaveText("conta.ofx");
  await expect(page.getByTestId("file-source")).toHaveText("OFX");
});

test("a file that cannot be read shows the translated reason, never a blank screen", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await goTo(page, "Importar");

  await dropFile(page, "notas.txt", "isto não é um extrato");
  await expect(page.getByTestId("read-error")).toContainText("Não foi possível ler notas.txt");
  await expect(page.getByTestId("read-error")).toContainText("Não reconheci este arquivo");
  await expect(page.getByTestId("dropzone")).toBeVisible();

  // A broken OFX names the offending tag, line and value.
  const broken = sample(ACCOUNT).toString("latin1").replace("<TRNAMT>3.21", "<TRNAMT>3,2x1");
  await dropFile(page, "quebrado.ofx", broken);
  const problem = page.getByTestId("read-error");
  await expect(problem).toContainText("Não foi possível ler quebrado.ofx");
  await expect(problem).toContainText("TRNAMT");
  await expect(problem).toContainText("3,2x1");

  // And a good file afterwards works: the screen recovered.
  await dropFile(page, ACCOUNT, sample(ACCOUNT));
  await expect(page.getByTestId("file-name")).toHaveText(ACCOUNT);
  await expect(page.getByTestId("read-error")).toBeHidden();
});

test("with no account of the right kind the screen offers to create one", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Importar");
  await dropFile(page, CARD, sample(CARD));
  await expect(page.getByText("Você ainda não tem um cartão de crédito")).toBeVisible();
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Contas" })).toBeVisible();
});

test("the review fits the minimum window and the responsive sizes", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createCard(page, "Nubank cartão");
  await review(page, ACCOUNT, "Nubank");
  await confirm(page, "Importar 22 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();
  await review(page, CARD, "Nubank cartão");

  for (const [width, height] of [[960, 600], [640, 800], [1024, 800], [1440, 800]]) {
    await page.setViewportSize({ width, height });
    const overflow = await page.evaluate(() => {
      const el = document.scrollingElement!;
      const main = document.querySelector("main")!;
      const list = document.querySelector(".list")!;
      return { page: el.scrollWidth - el.clientWidth, main: main.scrollWidth - main.clientWidth, list: list.scrollWidth - list.clientWidth };
    });
    expect(overflow, `review at ${width}x${height}`).toEqual({ page: 0, main: 0, list: 0 });
    const button = confirm(page, /^Importar \d+ lançamentos$/);
    const box = (await button.boundingBox())!;
    expect(box.x + box.width, `confirm button at ${width}`).toBeLessThanOrEqual(width);
  }
});
