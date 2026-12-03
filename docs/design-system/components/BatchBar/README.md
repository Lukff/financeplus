# BatchBar

Floating bar that appears with two or more rows selected, shows the count and the total of the selection and offers batch editing.

**Markup:** `<div role="toolbar" aria-label="Edição em lote" class="fp-batchbar">`, centered at the bottom of the table card (`position: absolute; bottom: 16px`, `z-batchbar`). Svelte: props `count`, `total` (number; formatted as a signed amount), `actions` (list of `{label, shortcut?, onClick}`) and event `clear`.

- In the register: "Categoria", "Tags", "Data", "Favorecido", "Conta".
- In the import: "Definir categoria", "Adicionar tag", "Favorecido", "Não importar".
- The total follows the amount rules (sign and tabular figures) and updates with each selection.
- Esc clears the selection; the bar goes away with `duration-base`.

Do not hide destructive actions here without confirmation. With one row selected, show the details panel instead of the bar.
