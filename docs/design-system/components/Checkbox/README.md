# Checkbox

Native checkbox tinted with `accent`, for row selection and independent options.

**Markup:** `<label class="fp-check"><input type="checkbox">Texto</label>`; in tables, the `input` goes directly in the cell with `aria-label` ("Selecionar Compra do mês"). Svelte: props `checked` (bind), `indeterminate`, `label`, `disabled`.

- We use the native control with `accent-color`: it keeps focus, keyboard and screen readers with no extra work.
- Table header: mixed state (`indeterminate`) when some of the rows are checked.
- Space checks the focused row; Shift+click selects a range; Ctrl+A selects everything filtered.
- To turn a setting on and off that takes effect immediately, use Toggle.
