# EmptyState

Empty state with an icon in a soft circle, a short title, one sentence and the next action; no illustration.

**Markup:** `.fp-empty` > `.fp-empty-ico` (18px Lucide icon) + `h3` + `p` + actions. For "nothing found", the circle is neutral (`surface-sunken` and `ink-muted`). Svelte: props `icon`, `title`, `text`, `actions` (`{label, variant, onClick, shortcut?}`), `tone` (`invite` | `neutral`).

- The title says what is empty in the user's vocabulary ("Nada em novembro ainda"), not "Sem dados".
- The sentence says what to do or why it is empty (a filter that is on).
- First time in a new ledger: an invitation to create the first account, with the same component.
- The block form centers itself horizontally in whatever holds it; a screen adds no wrapper or local CSS for that. A card that holds only an empty state uses `fp-card--center`.
- At most two actions; the main one is a `primary` Button.
- Compact (`fp-empty--compact`, Svelte `compact`): one line with the small icon on the left, for "nothing here" inside a section or a card that has other things ("Nada previsto para os próximos 30 dias"). No actions.
