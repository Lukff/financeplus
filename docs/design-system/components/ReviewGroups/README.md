# ReviewGroups

Lines reviewed a group at a time: the second view of the import review, beside the table ("Tabela" / "Grupos", a Segment).

**Markup:** progress and "Desfazer" on top; below, the list of groups (name and the lines still to review, a check once none is left) beside a card with the group's title, the accept button and its rows. Svelte: props `groups` (`{key, title, rows}`), `canUndo`, `onaccept(ids)`, `onundo`.

- **A row** says what it will become: tags, a dashed "Sugestão" tag that accepting adds, or a short text (a transfer, "Não importar").
- **A row that stands out** has a `warning-soft` ground and a warning badge that says why ("Diferente", "Sem tags").
- **Leaving a row out:** its checkbox. The button counts only the checked rows ("Aceitar 5 como propostas"), and the group stays open while rows are left.
- **Keys:** Enter accepts, Space leaves the row out, ↑ ↓ / J K move between rows, ← → between groups, Z undoes. The row under the cursor is `accent-soft` while the view has focus.
- The list of groups and the rows scroll inside themselves, so the actions stay visible at 960 × 600.
