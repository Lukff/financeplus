# FilterBar

Filter bar above a list: the most used filters stay in the row, the others in a "Filtros" panel, and each panel filter that is on appears as a pill.

**Markup:** `div[role=group]` > row (`fp-field` side by side, controls of a single height) + `details` with `summary.fp-btn--secondary` ("Filtros (n)") and `.fp-popover` with the fields; below, `accent-soft` pills (text and × button) and "Limpar filtros" (`quiet`). Svelte: `FilterBar.svelte` with props `label`, `pills` (`{key, label, onremove}`), `filtered`, `onclear` and snippets `main`, `more`, `end`.

- In the row: search and period. In the panel: amount, tag, payee, status, account, import, toggles.
- The pill says the filter and the value ("Conta: Nubank", "Só sem tags"); the × removes only that one.
- The panel opens toward the side that has room and closes with Esc or a click outside; a click inside does not close it.
- `end` takes what is not a filter (saved report filters), aligned to the right.
