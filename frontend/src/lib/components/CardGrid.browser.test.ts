import { describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import CardGridHarness from "../../test/CardGridHarness.svelte";

const box = (testid: string) => page.getByTestId(testid).element().getBoundingClientRect();
const inside = (testid: string, selector: string) =>
  page.getByTestId(testid).element().querySelector(selector)!.getBoundingClientRect();

describe("CardGrid", () => {
  test("a row follows its content, the chart fills it and an unpaired card takes the whole row", async () => {
    await render(CardGridHarness, { width: 800, content: 300 });
    await expect.element(page.getByTestId("chart")).toBeVisible();

    // As tall as the tallest content (plus the card's padding), not a fixed height.
    expect(box("content").height).toBeGreaterThan(300);
    expect(box("content").height).toBeLessThan(360);
    expect(box("chart").height).toBeCloseTo(box("content").height, 0);
    // No gap between the chart, which grew past its 100 px, and the link at the foot.
    const frame = inside("chart", ".fp-chart");
    expect(frame.height).toBeGreaterThan(180);
    expect(inside("chart", ".fp-card-foot").top - frame.bottom).toBeLessThan(20);

    expect(box("last").width).toBeCloseTo(box("area").width, 0);
    expect(box("last").height).toBeLessThan(260);
    const empty = inside("last", ".fp-empty");
    expect(empty.left + empty.width / 2).toBeCloseTo(box("last").left + box("last").width / 2, 0);
  });

  test("content over the cap scrolls inside its card, and a narrow area is one column", async () => {
    const { rerender } = await render(CardGridHarness, { width: 800, content: 900 });
    await expect.element(page.getByTestId("chart")).toBeVisible();
    expect(box("content").height).toBeCloseTo(420, 0);
    const body = page.getByTestId("content").element().querySelector(".fp-card-body")!;
    expect(body.scrollHeight).toBeGreaterThan(body.clientHeight);

    await rerender({ width: 600 });
    for (const name of ["content", "chart", "last"]) {
      await expect.poll(() => Math.round(box(name).width)).toBe(600);
    }
  });
});
