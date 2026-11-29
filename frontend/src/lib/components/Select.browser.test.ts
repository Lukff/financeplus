import { describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import Select from "./Select.svelte";

describe("Select", () => {
  test("a chosen name longer than the field ends in an ellipsis", async () => {
    const label = "Conta de um nome comprido demais para o campo";
    render(Select, { label: "Outra conta", options: [{ value: 1, label }], value: 1 });
    const select = page.getByLabelText("Outra conta");
    await expect.element(select).toBeVisible();
    expect(getComputedStyle(select.element()).textOverflow).toBe("ellipsis");
  });
});
