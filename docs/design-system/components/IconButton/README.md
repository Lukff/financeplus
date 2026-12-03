# IconButton

Icon-only button for repeated and obvious actions (close, more options, navigate month); always with `aria-label` and `title`.

**Markup:** `<button class="fp-iconbtn" aria-label="Fechar painel" title="Fechar painel · Esc">` with a 16px Lucide icon. Svelte: props `icon`, `label` (required: becomes `aria-label` and `title`, with the shortcut at the end), `variant` (`default` | `filled` | `soft` | `accent`), `size` (`sm` | `md`).

- `default`: close, back, pagination, row actions.
- `filled`: three-dot menu and actions on `surface` that need a visible target.
- `soft`: the main action in the collapsed sidebar (new entry).
- `accent`: the avatar of the open ledger in the collapsed bar.

Minimum target of 30px (`size-control-sm`). If the action is not universal, use a Button with text.
