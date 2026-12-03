# Menu (RowActions)

The "⋯" menu of a row: a short list of actions that do not fit visibly. `RowActions` joins the row's visible action with the menu.

**Markup:** `span.fp-row-actions` > optional visible action + `span.fp-menu` > `button.fp-iconbtn.fp-iconbtn--sm` (icon `ellipsis`, `aria-haspopup="menu"`, `aria-expanded`, `aria-label` that names the row: "Mais ações: Aluguel") + `div.fp-popover.fp-menu-pop[popover="manual"][role=menu]` with `button.fp-option[role=menuitem]` (optional icon + label), `hr.fp-menu-sep` before the deletion and `fp-option--negative` on destructive items. Svelte: `Menu.svelte` with props `label`, `items` (`{label, icon?, tone?: 'negative', ariaLabel?, onselect}`), `disabled`; `RowActions.svelte` with `label`, `items` and the `primary` snippet (the visible action).

- The list opens as `popover="manual"` (the browser's top layer), so the table scroll or a container with `overflow` does not clip it. `fixed` position, computed next to the button and flipped when there is not enough room.
- **Deletion last**, after a separator, in `negative` and with an icon; if the caller lists out of order, the menu reorders.
- Closes on a click outside (`pointerdown`), Esc (returns focus to "⋯"), Tab, scroll and resize. **Never closes on `focusout`**: pressing the mouse in a gap between items takes focus away for an instant, and closing there brings down WebView2.
- Keyboard: ↓ or ↑ on the button opens and focuses the first or last item; ↑↓ move through the items; Enter or Space runs. Focus goes back to "⋯" on picking, so a dialog opened by the item returns focus to the right place.
- Only one visible action per row, the rest here. Rules in Tables and density (Row actions).
