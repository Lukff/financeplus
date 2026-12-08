# Dialog

Modal window for decisions that interrupt: confirming something irreversible, resolving a sync divergence, creating a ledger.

**Markup:** `.fp-scrim` (veil, `z-dialog`) > `.fp-dialog[role=dialog][aria-modal=true]` with `aria-labelledby` and `aria-describedby` > header with `h2.fp-dialog-title` and a `×` button (`IconButton` `sm`, `Esc`) when dismissible, `p.fp-dialog-body`, content and `.fp-dialog-actions`. `--wide` for 560px. Svelte: props `open` (bind), `title`, `tone` (`default` | `danger`), `confirmLabel`, `cancelLabel`; events `confirm`, `cancel`.

- The title is the question, with the name of the object ("Excluir o perfil “Testes de importação”?").
- The text says the consequence and the way out ("Uma cópia fica em Backups por 30 dias").
- Header and footer: every dismissible dialog has `×` at the top right. With a pending action, the footer has `Cancelar` (`quiet`) to the left of the action, which goes on the right with verb and object; deletions use `danger`, and the initial focus goes to `Cancelar`.
- A dialog that only shows something (shortcuts, formats, details of a purchase, a notice that something cannot be deleted) has no footer: `×` and Esc close it. If it offers other actions ("Editar partes", "Alterar senha"), the button to leave them is `Fechar` (`quiet`), never `Cancelar`: there is nothing to cancel.
- Esc, a click on the veil and `×` go through the same cancel path (`beforeCancel` and close), except in the divergence, which demands a choice (`dismissible={false}` hides `×` and `Cancelar`).
- When the content does not fit, only the body scrolls (`.fp-dialog-scroll`, between the header and the buttons): title and footer stay in place, the scrollbar never runs past the header or the rounded corners, and buttons the content itself draws (`.fp-dialog-actions` inside the body) stick to the foot.
- Focus trapped inside the dialog and returned to the element that opened it.
- The veil is rendered at the end of `<body>`, with the base class `fp`, even when the dialog is declared inside a table row or a menu: nothing from the row (unwrapped text, forecast color, opacity) reaches the dialog. `.fp-dialog` sets its own color, alignment and text wrapping; long titles wrap into lines, they never scroll sideways.

Dialogs that **create** something (entry, schedule, account, limit) also follow the Creation dialogs pattern: few controls on opening, "Mais opções", main amount in `lg`, one focus ring. The footer accepts a note ("Falta: nome e valor").
