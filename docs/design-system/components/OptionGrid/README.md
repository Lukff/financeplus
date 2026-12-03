# OptionGrid

Choice of one among many options that need a word each (the type of a new account): a grid of bordered buttons, the chosen one in `accent-soft`.

**Markup:** `.fp-field` > `.fp-label` + grid (`repeat(n, 1fr)`, gap `space-2`) of `button[aria-pressed]` with the height of a control and `radius-md`. Svelte: `OptionGrid.svelte` with props `label`, `options` (`{value, label, short?}`), `value` (bind), `columns`.

- Up to five short options: use Segment (`fp-segment`). A long or growing list: Select.
- Short text on the button and the full name in `title` and in the accessible name when the name does not fit.
