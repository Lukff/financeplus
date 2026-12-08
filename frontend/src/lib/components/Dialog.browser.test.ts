import { describe, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { render } from "vitest-browser-svelte";
import Dialog from "./Dialog.svelte";
import DialogInRowHarness from "../../test/DialogInRowHarness.svelte";

// Uses Paraglide messages (default button labels), the focus rules and the Esc handling of the dialog.
const title = "Excluir o perfil “Testes”?";
const dialog = () => page.getByRole("dialog", { name: title });

describe("Dialog", () => {
  test("Esc cancels a dismissible dialog and closes it", async () => {
    const oncancel = vi.fn();
    render(Dialog, { open: true, title, confirmLabel: "Excluir", oncancel });
    await expect.element(dialog()).toBeVisible();
    await userEvent.keyboard("{Escape}");
    expect(oncancel).toHaveBeenCalledTimes(1);
    await expect.element(dialog()).not.toBeInTheDocument();
  });

  test("Esc does nothing on a non-dismissible dialog: it stays open", async () => {
    const oncancel = vi.fn();
    render(Dialog, { open: true, title, confirmLabel: "Excluir", dismissible: false, oncancel });
    await expect.element(dialog()).toBeVisible();
    await userEvent.keyboard("{Escape}");
    // Give a wrongly-closing handler time to run before asserting that nothing happened.
    await new Promise((r) => setTimeout(r, 100));
    expect(oncancel).not.toHaveBeenCalled();
    await expect.element(dialog()).toBeVisible();
  });

  test("× button cancels a dismissible dialog and respects beforeCancel", async () => {
    const oncancel = vi.fn();
    let allow = false;
    render(Dialog, { open: true, title, confirmLabel: "Excluir", beforeCancel: () => allow, oncancel });
    await expect.element(dialog()).toBeVisible();
    await page.getByRole("button", { name: "Fechar" }).click();
    expect(oncancel).not.toHaveBeenCalled();
    await expect.element(dialog()).toBeVisible();

    allow = true;
    await page.getByRole("button", { name: "Fechar" }).click();
    expect(oncancel).toHaveBeenCalledTimes(1);
    await expect.element(dialog()).not.toBeInTheDocument();
  });

  test("a dialog that only shows something has no footer: × closes it, there is no Cancelar", async () => {
    render(Dialog, { open: true, title });
    await expect.element(dialog()).toBeVisible();
    await expect.element(page.getByRole("button", { name: "Cancelar" })).not.toBeInTheDocument();
    await page.getByRole("button", { name: "Fechar" }).click();
    await expect.element(dialog()).not.toBeInTheDocument();
  });

  test("focus lands on the first action on open, and Tab wraps inside the dialog both ways", async () => {
    render(Dialog, { open: true, title, confirmLabel: "Excluir" });
    await expect.element(dialog()).toBeVisible();
    await expect.element(page.getByRole("button", { name: "Cancelar" })).toHaveFocus();
    await userEvent.keyboard("{Shift>}{Tab}{/Shift}");
    await expect.element(page.getByRole("button", { name: "Fechar" })).toHaveFocus();
    await userEvent.keyboard("{Shift>}{Tab}{/Shift}");
    await expect.element(page.getByRole("button", { name: "Excluir" })).toHaveFocus();
    await userEvent.keyboard("{Tab}");
    await expect.element(page.getByRole("button", { name: "Fechar" })).toHaveFocus();
    await userEvent.keyboard("{Tab}");
    await expect.element(page.getByRole("button", { name: "Cancelar" })).toHaveFocus();
  });
});

describe("Dialog opened from a table row", () => {
  test("inherits nothing from the row: it wraps its text, keeps its colors and never scrolls sideways", async () => {
    const long = "Marcar como realizado: Sinal da decoração do salão de festas da família";
    render(DialogInRowHarness, { title: long });
    const el = page.getByRole("dialog", { name: long }).element() as HTMLElement;
    const title = el.querySelector(".fp-dialog-title")!;
    const css = getComputedStyle(el);

    expect(el.closest(".fp-tr")).toBeNull();
    expect(getComputedStyle(title).whiteSpace).toBe("normal");
    expect(css.opacity).toBe("1");
    expect(getComputedStyle(el.parentElement!).opacity).toBe("1");
    expect(getComputedStyle(title).color).not.toBe(getComputedStyle(document.querySelector(".fp-tr--forecast")!).color);
    expect(el.scrollWidth).toBeLessThanOrEqual(el.clientWidth);
    expect(title.getBoundingClientRect().height).toBeGreaterThan(30); // two lines

    await page.getByRole("button", { name: "Descartar" }).click();
    await expect.element(page.getByRole("dialog", { name: long })).not.toBeInTheDocument();
  });
});
