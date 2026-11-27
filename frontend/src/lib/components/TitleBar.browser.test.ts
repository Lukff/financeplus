import { describe, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import TitleBar from "./TitleBar.svelte";

// Windows reads `--wails-non-client-region` as plain rectangles (the outermost element of each run):
// the caption must never cover the command button, or a click on it would start a window drag instead.
const region = (el: Element) => getComputedStyle(el).getPropertyValue("--wails-non-client-region").trim();

function captionRects(root: Element): DOMRect[] {
  return [...root.querySelectorAll("*")]
    .filter((el) => region(el) === "caption" && region(el.parentElement!) !== "caption")
    .map((el) => el.getBoundingClientRect());
}

const overlaps = (a: DOMRect, b: DOMRect) =>
  a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

describe("TitleBar", () => {
  test("window buttons carry their regions and the caption leaves the command clickable", async () => {
    const oncommand = vi.fn();
    const onmaximize = vi.fn();
    await render(TitleBar, { commandShortcut: "Ctrl K", oncommand, onmaximize });

    const cmd = page.getByRole("button", { name: /Buscar ou executar um comando/ });
    const min = page.getByRole("button", { name: "Minimizar" });
    const max = page.getByRole("button", { name: "Maximizar" });
    const close = page.getByRole("button", { name: "Fechar" });

    expect(region(min.element())).toBe("minimize");
    expect(region(max.element())).toBe("maximize");
    expect(region(close.element())).toBe("close");
    expect(region(cmd.element())).toBe("");

    const bar = cmd.element().closest(".fp-titlebar")!;
    const captions = captionRects(bar);
    expect(captions.length).toBeGreaterThan(0);
    const cmdRect = cmd.element().getBoundingClientRect();
    for (const rect of captions) expect(overlaps(rect, cmdRect)).toBe(false);

    await userEvent.click(cmd);
    expect(oncommand).toHaveBeenCalledOnce();
    await userEvent.click(max);
    expect(onmaximize).toHaveBeenCalledOnce();
  });

  test("maximized swaps the label to Restaurar; no command without a handler; controls can be hidden", async () => {
    const first = await render(TitleBar, { maximized: true });
    await expect.element(page.getByRole("button", { name: "Restaurar" })).toBeVisible();
    expect(page.getByRole("button", { name: /Buscar/ }).elements()).toHaveLength(0);
    await first.unmount();

    await render(TitleBar, { controls: false });
    expect(page.getByRole("button", { name: /Restaurar|Maximizar|Minimizar|Fechar/ }).elements()).toHaveLength(0);
  });
});
