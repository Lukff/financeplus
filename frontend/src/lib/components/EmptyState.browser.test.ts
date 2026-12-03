import { describe, expect, test } from "vitest";
import { render } from "vitest-browser-svelte";
import Inbox from "@lucide/svelte/icons/inbox";
import EmptyState from "./EmptyState.svelte";

// A screen drops EmptyState into any container; only real CSS shows where it lands.
async function place(compact: boolean, containerStyle: string) {
  const { container } = await render(EmptyState, { icon: Inbox, title: "Nada", compact });
  container.style.cssText = `width: 800px; ${containerStyle}`;
  const outer = container.getBoundingClientRect();
  const box = container.querySelector(".fp-empty")!.getBoundingClientRect();
  return { left: box.left - outer.left, right: outer.right - box.right, width: box.width };
}

describe("EmptyState", () => {
  test.each([
    ["a block", ""],
    ["a flex column", "display: flex; flex-direction: column"],
  ])("the block form centers itself in %s", async (_name, style) => {
    const { left, right, width } = await place(false, style);
    expect(width).toBeLessThan(800);
    expect(left).toBeGreaterThan(0);
    expect(left).toBeCloseTo(right, 0);
  });

  test.each([
    ["a block", ""],
    ["a flex column", "display: flex; flex-direction: column"],
  ])("the compact form fills %s", async (_name, style) => {
    expect(await place(true, style)).toEqual({ left: 0, right: 0, width: 800 });
  });
});
