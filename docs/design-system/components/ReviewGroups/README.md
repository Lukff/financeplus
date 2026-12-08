# ReviewGroups

Lines reviewed a group at a time: the second view of the import review, beside the table ("Tabela" / "Grupos", a Segment).

**Markup:** progress and "Desfazer" on top; below, the list of groups (name and the lines still to review, a check once none is left) beside a card with the group's title, the accept button and its rows. Svelte: props `groups` (`{key, title, rows}`), `canUndo`, `onaccept(ids)`, `onundo`, bindable `activeKey` and `left` (rows left out), and for a choice `choices` (snippet), `choosing` and `onchoicekey(key)`.

- **A row** says what it will become: tags, a dashed "Sugestão" tag that accepting adds, or a short text (a transfer, "Não importar").
- **A row that stands out** has a `warning-soft` ground and a warning badge that says why ("Diferente", "Sem tags").
- **Leaving a row out:** its checkbox. The button counts only the checked rows ("Aceitar 5 como propostas"), and the group stays open while rows are left.
- **A choice for the group** (`ReviewChoices`, between the title and the rows): "Tags", "Favorecido", "Outra conta", "Não importar" and the group's likely tags, numbered 1 to 5. A button reveals its field, already focused. The rows show the result, the accept button reads "Aplicar sua escolha a N", and "Voltar às propostas" (Esc) drops it. A chosen tag replaces only the tag of its own tree.
- **Choice keys:** G tags, F payee, T other account, X "não importar". No key acts while typing in a field.
- **Keys:** Enter accepts, Space leaves the row out, ↑ ↓ / J K move between rows, ← → between groups, Z undoes. The row under the cursor is `accent-soft` while the view has focus.
- The list of groups and the rows scroll inside themselves, so the actions stay visible at 960 × 600.
- **Rows with nothing in common** (`single` group, "Avulsos"): one at a time, its position in the title, the row rendered by the `solo` snippet with its own controls (`shownRow` says which), and "Aceitar e ver a próxima". Space and the choice keys do not apply; ↑ ↓ show another row.
- **Short windows:** changing group or accepting brings the whole view up on screen; while a field is open the key hint is hidden.
