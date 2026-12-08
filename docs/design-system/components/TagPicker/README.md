# TagPicker

Tag field with tree search, results grouped by tag group and creation on the spot; respects exclusive groups such as "Categoria".

**Markup:** multiline `.fp-control` with removable TagChips and an `input[role=combobox]`; `.fp-popover[role=listbox]` with a `.fp-listhead` per group, `.fp-option` with the chip inside and `.fp-option--create` at the end. Svelte: props `value` (list of ids, bind), `groups` (`{id, name, exclusive}`), `tags` (tree `{id, name, parentId, groupId, slot}`), `allowCreate` (default `true`), `autofocus`.

- Search matches any level: "merc" finds `alimentação › mercado`. The matched part is in `mark`.
- Exclusive group ("Categoria"): the title says "uma por lançamento"; choosing another replaces the previous one.
- Tags of free groups ("Projeto", "Pessoa") appear as a hollow chip (`fp-chip--free`); the "Categoria" is the filled chip.
- Create: Ctrl+Enter creates the tag with the typed text in the group of the focused result; for a subtag, type `pai › filha` or `pai/filha`.
- → enters the subtags, ← goes back; Backspace with the field empty removes the last chip.
- A new tag gets the next free color slot (see Data visualization).
- A picker revealed by a button ("Mudar", "Escolher") comes open, with the focus in its search (`startOpen`).
