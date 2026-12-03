import { describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import Select from "./Select.svelte";

describe("Select", () => {
  // Choosing by hand stops the browser from following the options' `selected` attribute.
  test("follows a value changed from outside after the user has chosen", async () => {
    const options = ["a", "b", "c"].map((value) => ({ value, label: value }));
    const { rerender } = await render(Select, { label: "Letra", options, value: "a" });
    const select = page.getByLabelText("Letra");
    await select.selectOptions("b");
    await select.selectOptions("c");
    await rerender({ value: "b" });
    await expect.element(select).toHaveValue("b");
  });

  test("a chosen name longer than the field ends in an ellipsis", async () => {
    const label = "Conta de um nome comprido demais para o campo";
    render(Select, { label: "Outra conta", options: [{ value: 1, label }], value: 1 });
    const select = page.getByLabelText("Outra conta");
    await expect.element(select).toBeVisible();
    expect(getComputedStyle(select.element()).textOverflow).toBe("ellipsis");
  });
});
