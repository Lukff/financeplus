import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

const theme = (page: import("@playwright/test").Page) => page.evaluate(() => document.documentElement.dataset.theme);

test("the theme setting overrides and then follows the system", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await openLedger(page);
  await goTo(page, "Configurações");

  const group = page.getByRole("group", { name: "Tema" });
  await expect(group.getByRole("button", { name: "Sistema" })).toHaveAttribute("aria-pressed", "true");
  expect(await theme(page)).toBe("light");

  await group.getByRole("button", { name: "Escuro" }).click();
  await expect(group.getByRole("button", { name: "Escuro" })).toHaveAttribute("aria-pressed", "true");
  expect(await theme(page)).toBe("dark");

  await page.emulateMedia({ colorScheme: "light" });
  expect(await theme(page)).toBe("dark");

  await page.reload();
  await expect.poll(() => theme(page)).toBe("dark");

  await openLedger(page);
  await goTo(page, "Configurações");
  await page.getByRole("group", { name: "Tema" }).getByRole("button", { name: "Claro" }).click();
  expect(await theme(page)).toBe("light");

  await page.getByRole("group", { name: "Tema" }).getByRole("button", { name: "Sistema" }).click();
  await page.emulateMedia({ colorScheme: "dark" });
  await expect.poll(() => theme(page)).toBe("dark");
  await page.emulateMedia({ colorScheme: "light" });
  await expect.poll(() => theme(page)).toBe("light");
});

test("Configurações names the version and its date", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Configurações");
  await page.getByRole("tab", { name: "Este computador" }).click();

  const about = page.getByTestId("settings-about");
  await expect(about.getByRole("heading", { name: "Sobre o FinancePlus" })).toBeVisible();
  await expect(about).toContainText("Versão 0.0.0-mock · 02/12/2026");
});

test("each setting is in one of the two tabs", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Configurações");

  await expect(page.getByRole("tab", { name: "Este perfil" })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("group", { name: "Tema" })).toBeVisible();
  await expect(page.getByTestId("settings-about")).toHaveCount(0);

  await page.getByRole("tab", { name: "Este computador" }).click();
  await expect(page.getByTestId("settings-about")).toBeVisible();
  await expect(page.getByRole("group", { name: "Tema" })).toHaveCount(0);
});

test("the start screen opens the computer's settings with no profile", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Este computador" }).click();
  await expect(page.getByTestId("settings-about")).toBeVisible();
  await expect(page.getByRole("tab")).toHaveCount(0);

  await page.getByRole("button", { name: "Voltar para a tela inicial" }).click();
  await expect(page.getByTestId("settings-about")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Este computador" })).toBeFocused();
});

test("the text size applies at once, on the start screen too", async ({ page }) => {
  const root = () => page.evaluate(() => getComputedStyle(document.documentElement).fontSize);
  await page.goto("/");
  await expect.poll(root).toBe("17.6px");
  await page.getByRole("button", { name: "Este computador" }).click();
  await page.getByRole("group", { name: "Tamanho do texto" }).getByRole("button", { name: "Grande" }).click();
  await expect.poll(root).toBe("19.2px");
  await page.reload();
  await expect.poll(root).toBe("19.2px");
});

test("at the largest text size, dates and amounts are not cut in the smallest window", async ({ page }) => {
  await page.setViewportSize({ width: 945, height: 600 });
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 123456789 }],
    entries: [{ amount: 98765432, description: "Imóvel", account: "Nubank", date: "2026-10-20" }],
  });
  await goTo(page, "Configurações");
  await page.getByRole("tab", { name: "Este computador" }).click();
  await page.getByRole("group", { name: "Tamanho do texto" }).getByRole("button", { name: "Grande" }).click();
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank" }).click();
  await expect(page.getByText("20/10/2026")).toBeVisible();
  const cut = await page
    .locator(".fp-tr > *")
    .evaluateAll((cells) =>
      cells
        .filter((c) => /\d{2}\/\d{2}\/\d{4}|\d,\d{2}/.test(c.textContent ?? "") && c.scrollWidth > c.clientWidth)
        .map((c) => c.textContent?.trim()),
    );
  expect(cut).toEqual([]);
});
