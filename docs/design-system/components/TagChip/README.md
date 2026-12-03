# TagChip

Pill that shows a tag with the color of its slot; filled for the "Categoria", hollow for tags of free groups.

**Markup:** `<span class="fp-chip fp-chip--t2"><span>alimentação › mercado</span></span>`; the color dot is drawn by the chip itself. Variants: `--t1` to `--t8` (slot), `--free` ("Projeto", "Pessoa" and other non-exclusive groups), `--transfer`, `--empty` ("Sem categoria"), `--add`, `--more` (+N), `--lg` (forms, with `.fp-chip-x` to remove). Svelte: props `tag` (`{name, path, slot, exclusive}`), `size`, `removable`, event `remove`.

- The color comes from the slot of the top-level tag; subtags inherit it (`alimentação › mercado` uses the slot of "alimentação").
- Show the full path where there is room; the parent goes in `.fp-chip-parent` (lighter). In narrow columns, only the last level, with the path in `title`.
- In tables, show the first tag and, if there are others, a `+N` chip (`--more`) with the paths of the others separated by commas in `title` and `aria-label`. It only appears when there are others; do not show "+0".
- "Sem categoria" is a warning: dashed `warning`, always clickable to choose.
- The chip text uses `tag-N-ink` on `tag-N-bg` (6:1 or more in both themes); color is never the only clue, the name is always written.
