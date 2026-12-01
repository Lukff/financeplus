import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// The Importar drop zone names only the accepted file types; "Ver detalhes" lists every supported
// source. Both come from ImportService.Sources (the mock lists the same four sources as the Go
// registry), so no screen keeps a list of its own.

test("the drop zone shows only the accepted types and details lists every supported format", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Importar");

  const zone = page.getByTestId("dropzone");
  await expect(zone).toContainText("Formatos aceitos: OFX, QFX, CSV e PDF.");
  await expect(zone).not.toContainText("Mercado Pago");
  await expect(zone).not.toContainText("Nubank");

  const opener = zone.getByRole("button", { name: "Ver detalhes" });
  await opener.click();

  const dialog = page.getByRole("dialog", { name: "Formatos aceitos" });
  await expect(dialog).toBeVisible();
  const items = dialog.getByTestId("import-sources").getByRole("listitem");
  await expect(items).toHaveCount(4);

  const ofx = items.filter({ hasText: "OFX (Nubank e outros bancos)" });
  await expect(ofx).toContainText("OFX");
  await expect(ofx).toContainText("QFX");
  await expect(ofx).toContainText("Importa: extrato de conta, fatura de cartão");

  const account = items.filter({ hasText: "Mercado Pago, extrato da conta" });
  await expect(account).toContainText("CSV");
  await expect(account).toContainText("Importa: extrato de conta");
  await expect(account).not.toContainText("fatura de cartão");

  const generic = items.filter({ hasText: "CSV de qualquer banco" });
  await expect(generic).toContainText("Importa: extrato de conta, fatura de cartão");
  await expect(generic).toContainText("você diz qual coluna é a data", { ignoreCase: true });

  const card = items.filter({ hasText: "Mercado Pago, fatura do cartão" });
  await expect(card).toContainText("PDF");
  await expect(card).toContainText("Importa: fatura de cartão");

  // It closes with Escape and gives the focus back to the button that opened it.
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(opener).toBeFocused();
});

test("the details dialog opens and closes from the keyboard alone", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Importar");

  const opener = page.getByTestId("dropzone").getByRole("button", { name: "Ver detalhes" });
  await opener.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Formatos aceitos" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("nada sai daqui");

  await dialog.getByRole("button", { name: "Fechar" }).click();
  await expect(dialog).toBeHidden();
  await expect(opener).toBeFocused();
});
