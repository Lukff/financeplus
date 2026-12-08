import { describe, expect, test } from "vitest";
import { render } from "vitest-browser-svelte";
import "./charts.css";
import ColumnChart from "./ColumnChart.svelte";

// The chart library estimates label widths from a font size of its own; the app's CSS draws them
// larger, so month labels that "fit" in the estimate print on top of each other.
const categories = Array.from({ length: 12 }, (_, i) => ({
  key: `m${i}`,
  label: `mar/${14 + i}`,
  values: { a: 1000 },
}));

describe("ColumnChart", () => {
  test("month labels never touch, also with the large text size", async () => {
    document.documentElement.style.fontSize = "20px";
    const { container } = await render(ColumnChart, {
      categories,
      series: [{ key: "a", label: "A", color: "gray" }],
      ariaLabel: "chart",
    });
    container.style.width = "520px";
    const labels = () =>
      [...container.querySelectorAll("text")]
        .filter((t) => t.textContent?.includes("/"))
        .map((t) => t.getBoundingClientRect())
        .sort((a, b) => a.left - b.left);
    const gaps = () =>
      labels()
        .slice(1)
        .map((r, i) => r.left - labels()[i].right);
    await expect.poll(() => labels().length).toBeGreaterThan(1);
    for (let width = 460; width <= 700; width += 40) {
      container.style.width = `${width}px`;
      await expect.poll(() => Math.min(...gaps()), { message: `at ${width}px` }).toBeGreaterThanOrEqual(4);
    }
    document.documentElement.style.fontSize = "";
  });
});
