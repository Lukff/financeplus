# Section

A block with a title inside the page: the title in `text-title-3` and, on the right, at most one action or a short note.

**Markup:** `section.fp-section` (column with gap `space-3`) > `div.fp-section-head` (title and action, the height of a control) + content. Svelte: `Section.svelte` with `title`, `level` (2 | 3) and the `aside` snippet.

- `h2` right below the page title; `h3` inside a card or a dialog. The level follows the order of the titles, never the size.
- "Nothing here" inside a section is the compact EmptyState, on one line, not loose text.

## Screen layout

- `fp-screen`: the screen is a column of blocks with a single gap, `space-4`.
- `fp-stack`: `space-3` stack (forms, blocks of a card).
- `fp-actions`: row of buttons aligned to the right, gap `space-2` (footer and action bar). In a card that explains an action, the button stays on the left, under the text (`fp-row`).
- `fp-plain`: list without markers or indent.

A screen does not declare these names again in its own CSS; it uses the classes.
