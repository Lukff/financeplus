# SidePanel

Side panel with the details of the focused entry, with the fields in plain language and the accounting layer (splits) kept in a dashed block that expands.

**Markup:** `aside.fp-panel` (width `size-panel`) with header (context + close), type in a Badge, title, `fp-amount--lg`, `.fp-flow` ("Saiu de" → "Foi para"), fields and `details.fp-advanced` > `summary` + `.fp-splits` > `.fp-split`. Svelte: props `transaction`, `selectionInfo` ("2 de 3 selecionados"), `advancedOpen` (bind, remembered per user); events `close`, `change`.

- Opens with Enter on the focused row or with a click; closes with Esc. Comes in with `duration-slow`.
- From → To uses the names the user recognizes (Nubank → Gastos). The root account names ("Ativos", "Despesas") appear only inside advanced mode.
- Advanced mode starts closed. Closed, the summary shows "2 partidas · equilibrado"; open, it lists account, type ("Débito" or "Crédito") and amount, with the tag of each split, and offers "Dividir em categorias".
- An unbalanced transaction shows "Faltam R$ X para fechar" in `negative` and blocks saving.
- Fields editable directly in the panel; each change saves itself and shows a Toast with "Desfazer".
