import { describe, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import MoneyInput from "./MoneyInput.svelte";

describe("MoneyInput", () => {
  test("fills from the right, digits only; a typed minus is rejected", async () => {
    render(MoneyInput, { label: "Quanto" });
    const input = page.getByLabelText("Quanto");
    await input.fill("-1500");
    await expect.element(input).toHaveValue("15,00");
    await userEvent.keyboard("-");
    await expect.element(input).toHaveValue("15,00");
    await input.fill("123456789");
    await expect.element(input).toHaveValue("1.234.567,89");
    await input.fill("");
    await expect.element(input).toHaveValue("");
  });

  test("negative tone is a data hook plus a screen-reader note, not only a color", async () => {
    render(MoneyInput, { label: "Saldo", value: 10000, tone: "negative", toneNote: "Saldo negativo" });
    await expect.element(page.getByLabelText("Saldo")).toHaveValue("100,00");
    const control = page.getByLabelText("Saldo").element().closest(".fp-control")!;
    expect(control.getAttribute("data-tone")).toBe("negative");
    expect(control.textContent).toContain("−R$");
    await expect.element(page.getByLabelText("Saldo")).toHaveAccessibleDescription("Saldo negativo");
  });

  test("uses currency symbol and formats 0-decimal and 3-decimal currencies", async () => {
    render(MoneyInput, { label: "Dólar", currency: "USD", value: 123456 });
    await expect.element(page.getByLabelText("Dólar")).toHaveValue("1.234,56");
    expect(page.getByLabelText("Dólar").element().closest(".fp-control")!.textContent).toContain("$");

    render(MoneyInput, { label: "Iene", currency: "JPY" });
    const jpyInput = page.getByLabelText("Iene");
    await jpyInput.fill("1234");
    await expect.element(jpyInput).toHaveValue("1.234");

    render(MoneyInput, { label: "Dinar", currency: "BHD" });
    const bhdInput = page.getByLabelText("Dinar");
    await bhdInput.fill("12345");
    await expect.element(bhdInput).toHaveValue("12,345");
  });
});
