import { describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import Amount from "./Amount.svelte";

// The text, sign and class logic of Amount and Badge is covered in Node (atoms.test.ts, format.test.ts).
// Only what needs real CSS stays here.
describe("Amount", () => {
  test("size lg applies the 30px Pomar amount", async () => {
    render(Amount, { value: 100, size: "lg", "data-testid": "a" });
    expect(getComputedStyle(page.getByTestId("a").element()).fontSize).toBe("30px");
  });
});
