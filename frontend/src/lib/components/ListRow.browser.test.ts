import { describe, expect, test } from "vitest";
import { page, userEvent } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import RowHarness from "../../test/RowHarness.svelte";

// Pomar row actions: icon actions take no room and are transparent until hover or keyboard focus,
// so amounts sit at the row's edge (ListRow.svelte styles). Ported from the register/row-menu E2E checks.
const style = (el: Element) => getComputedStyle(el);

describe("ListRow icon actions", () => {
  test("hidden at rest, revealed on hover, on keyboard focus and while the menu is open", async () => {
    render(RowHarness);
    const row = page.getByTestId("row");
    const trigger = page.getByRole("button", { name: "Mais ações: Café" });
    const actions = () => row.element().querySelector(".fp-row-actions")!;
    const btn = () => trigger.element();

    // Park the pointer away from the row first, so a hover left over from an earlier test cannot leak in.
    await userEvent.unhover(row);
    // At rest: transparent, no room (max-width 0), but still in the DOM and focusable.
    await expect.poll(() => style(btn()).opacity).toBe("0");
    expect(style(actions()).maxWidth).toBe("0px");

    await userEvent.hover(row);
    await expect.poll(() => style(btn()).opacity).toBe("1");
    expect(style(actions()).maxWidth).toBe("none");

    await userEvent.unhover(row);
    await expect.poll(() => style(btn()).opacity).toBe("0");

    // Keyboard focus reveals it too (focus-within), and the open menu keeps it shown.
    (btn() as HTMLElement).focus();
    await expect.poll(() => style(btn()).opacity).toBe("1");
    expect(style(actions()).maxWidth).toBe("none");
    await userEvent.keyboard("{Enter}");
    await expect.element(page.getByRole("menuitem", { name: "Excluir" })).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await expect.element(trigger).toHaveFocus();
  });

  test("the menu popup is in the top layer and fully inside the viewport", async () => {
    render(RowHarness);
    // At rest the icon has no room (an amount covers it), so open it the keyboard way.
    (page.getByRole("button", { name: "Mais ações: Café" }).element() as HTMLElement).focus();
    await userEvent.keyboard("{Enter}");
    const item = page.getByRole("menuitem", { name: "Excluir" });
    await expect.element(item).toBeVisible();
    const popup = item.element().closest("[popover]")!;
    expect(popup.matches(":popover-open")).toBe(true);
    const r = item.element().getBoundingClientRect();
    expect(r.top >= 0 && r.bottom <= innerHeight && r.left >= 0 && r.right <= innerWidth).toBe(true);
  });
});
