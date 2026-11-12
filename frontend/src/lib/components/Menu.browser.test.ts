import { describe, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import Menu from "./Menu.svelte";

// Ported from e2e/row-menu.spec.ts (keyboard, focus return, press outside). The E2E spec keeps the real
// mouse down/up on the popup edge (WebView2 crash regression).
function mount(onselect = vi.fn(), negativeFirst = false) {
  const change = { label: "Mudar só esta", onselect };
  const skip = { label: "Pular esta", onselect };
  const del = { label: "Excluir esta", tone: "negative" as const, onselect };
  render(Menu, {
    label: "Mais ações: Aluguel",
    items: negativeFirst ? [del, change, skip] : [change, skip, del],
  });
  return { onselect, trigger: page.getByRole("button", { name: "Mais ações: Aluguel" }), items: page.getByRole("menuitem") };
}

describe("Menu", () => {
  test("trigger announces the menu; the items open on click", async () => {
    const { trigger, items } = mount();
    await expect.element(trigger).toHaveAttribute("aria-haspopup", "menu");
    await expect.element(trigger).toHaveAttribute("aria-expanded", "false");
    await trigger.click();
    await expect.element(trigger).toHaveAttribute("aria-expanded", "true");
    await expect.element(items.nth(0)).toHaveTextContent("Mudar só esta");
    expect(items.elements()).toHaveLength(3);
  });

  test("deletion is rendered last, after a separator, even when the caller lists it first", async () => {
    const { trigger, items } = mount(vi.fn(), true);
    await trigger.click();
    await expect.element(items.nth(0)).toHaveTextContent("Mudar só esta");
    await expect.element(items.nth(1)).toHaveTextContent("Pular esta");
    await expect.element(items.nth(2)).toHaveTextContent("Excluir esta");
    expect(page.getByRole("separator").elements()).toHaveLength(1);
    // Document order: the separator sits between the plain items and the deletion.
    const sep = page.getByRole("separator").element();
    expect(sep.compareDocumentPosition(items.nth(2).element()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(sep.compareDocumentPosition(items.nth(1).element()) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy();
    const color = (i: number) => getComputedStyle(items.nth(i).element()).color;
    expect(color(2)).not.toBe(color(1));
  });

  test("the keyboard opens the menu, moves between items and Esc returns the focus", async () => {
    const { trigger, items } = mount();
    (trigger.element() as HTMLElement).focus();
    await userEvent.keyboard("{Enter}");
    await expect.element(items.first()).toHaveFocus();
    await userEvent.keyboard("{ArrowDown}");
    await expect.element(items.nth(1)).toHaveFocus();
    await userEvent.keyboard("{End}");
    await expect.element(items.nth(2)).toHaveFocus();
    await userEvent.keyboard("{ArrowDown}");
    await expect.element(items.first()).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}");
    await expect.element(items.nth(2)).toHaveFocus();
    await userEvent.keyboard("{Home}");
    await expect.element(items.first()).toHaveFocus();

    await userEvent.keyboard("{Escape}");
    await expect.element(page.getByRole("menu")).not.toBeInTheDocument();
    await expect.element(trigger).toHaveFocus();
    await expect.element(trigger).toHaveAttribute("aria-expanded", "false");
  });

  test("Space opens, Enter on an item runs it and closes the menu with the focus back on the trigger", async () => {
    const { trigger, onselect } = mount();
    (trigger.element() as HTMLElement).focus();
    await userEvent.keyboard(" ");
    await expect.element(page.getByRole("menu")).toBeVisible();
    await userEvent.keyboard("{ArrowDown}");
    await userEvent.keyboard("{Enter}");
    expect(onselect).toHaveBeenCalledTimes(1);
    await expect.element(page.getByRole("menu")).not.toBeInTheDocument();
    await expect.element(trigger).toHaveFocus();
  });

  test("a real press outside closes the menu", async () => {
    const outside = document.createElement("button");
    outside.textContent = "Fora do menu";
    document.body.append(outside);
    try {
      const { trigger } = mount();
      await trigger.click();
      await expect.element(page.getByRole("menu")).toBeVisible();
      await page.getByRole("button", { name: "Fora do menu" }).click();
      await expect.element(page.getByRole("menu")).not.toBeInTheDocument();
      await expect.element(trigger).toHaveAttribute("aria-expanded", "false");
    } finally {
      outside.remove();
    }
  });

  test("Tab leaves the menu and closes it", async () => {
    const { trigger } = mount();
    await trigger.click();
    await expect.element(page.getByRole("menu")).toBeVisible();
    await userEvent.keyboard("{Tab}");
    await expect.element(page.getByRole("menu")).not.toBeInTheDocument();
    await expect.element(trigger).toHaveAttribute("aria-expanded", "false");
  });

  // An extra to the E2E regression: a click on the separator, which cannot take focus.
  test("a press inside the open menu, even on the separator, does not close it", async () => {
    const { trigger } = mount();
    await trigger.click();
    const menu = page.getByRole("menu");
    await expect.element(menu).toBeVisible();
    await page.getByRole("separator").click({ force: true });
    await expect.element(menu).toBeVisible();
    await expect.element(trigger).toHaveAttribute("aria-expanded", "true");
  });
});
