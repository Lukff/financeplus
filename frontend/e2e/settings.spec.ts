import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

const theme = (page: import("@playwright/test").Page) =>
  page.evaluate(() => document.documentElement.dataset.theme);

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

  // An explicit choice ignores the OS changing underneath it.
  await page.emulateMedia({ colorScheme: "light" });
  expect(await theme(page)).toBe("dark");

  // The choice survives a reload.
  await page.reload();
  await expect.poll(() => theme(page)).toBe("dark");

  await openLedger(page);
  await goTo(page, "Configurações");
  await page.getByRole("group", { name: "Tema" }).getByRole("button", { name: "Claro" }).click();
  expect(await theme(page)).toBe("light");

  // "Sistema" follows the OS live.
  await page.getByRole("group", { name: "Tema" }).getByRole("button", { name: "Sistema" }).click();
  await page.emulateMedia({ colorScheme: "dark" });
  await expect.poll(() => theme(page)).toBe("dark");
  await page.emulateMedia({ colorScheme: "light" });
  await expect.poll(() => theme(page)).toBe("light");
});
