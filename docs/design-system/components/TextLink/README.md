# TextLink

Text link: leads somewhere else or does a small action inside a sentence ("Regras", "Informar saldo inicial", "Ver só essas contas").

**Markup:** `a` (or `button` when it does not navigate) with no border or background, underlined only on hover and focus (`text-underline-offset: 2px`). Svelte: `TextLink.svelte` with props `href` or `onclick`, `tone` (`action` | `name`) and `truncate`.

- `action`: color `accent-ink`. An action or a destination written in the sentence.
- `name`: color of the surrounding text. The name of something that opens its place (an account, an import file, an entry); `truncate` cuts with "…" on one line.
- Never the browser's default color and underline.
- Going back to the previous screen is BackLink: "← Contas" in `ink-muted`, above the title (see Page).
