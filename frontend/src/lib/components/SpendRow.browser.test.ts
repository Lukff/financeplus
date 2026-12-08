import { createRawSnippet } from "svelte";
import { describe, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import SpendRow from "./SpendRow.svelte";

// The "+ Definir limite" action of a row without a limit only shows on hover and keyboard focus
// (SpendRow.svelte styles), and the bar of a row with a limit is capped at the full track.
const action = createRawSnippet(() => ({ render: () => `<button type="button">Definir</button>` }));

describe("SpendRow", () => {
  test("action hidden at rest, shown on hover and on focus", async () => {
    render(SpendRow, { label: "Lazer", value: 32000, largest: 100000, action, testid: "row" });
    const button = page.getByRole("button", { name: "Definir" });
    const holder = () => button.element().parentElement!;
    await userEvent.unhover(page.getByTestId("row"));
    await expect.poll(() => getComputedStyle(holder()).opacity).toBe("0");
    await userEvent.hover(page.getByTestId("row"));
    await expect.poll(() => getComputedStyle(holder()).opacity).toBe("1");
    await userEvent.unhover(page.getByTestId("row"));
    (button.element() as HTMLButtonElement).focus();
    await expect.poll(() => getComputedStyle(holder()).opacity).toBe("1");
  });

  test("over the limit: full bar and the overshoot in words", async () => {
    render(SpendRow, { label: "Alimentação", value: 194000, limit: 180000, largest: 0, testid: "over" });
    const row = page.getByTestId("over").element();
    const fill = row.querySelector(".fill")!;
    const track = row.querySelector(".track")!;
    expect(fill.getBoundingClientRect().width).toBeCloseTo(track.getBoundingClientRect().width, 0);
    await expect.element(page.getByText("R$ 140,00 acima")).toBeVisible();
  });

  test("compared with another row: the shared part of the bar, both amounts, and the limit note stays", async () => {
    render(SpendRow, { label: "Mercado", value: 20000, limit: 40000, largest: 0, shared: 5000, testid: "cmp" });
    const row = page.getByTestId("cmp").element();
    const width = (selector: string) => row.querySelector(selector)!.getBoundingClientRect().width;
    expect(width(".fill--shared")).toBeCloseTo(width(".track") / 8, 0);
    await expect.element(page.getByText("R$ 50,00 de R$ 200,00")).toBeVisible();
    await expect.element(page.getByText("de R$ 400,00")).toBeVisible();
  });
});
