# Creation dialogs

Pattern for the dialogs that create something: new entry, new schedule, new account, budget limit. The Dialog component provides the shell; these rules say what goes into it. The idea: the common path fits in one glance, and the rare one is a click away.

## What shows on opening

- At most **six controls** visible on opening, where possible. Each field, selector or group of buttons counts as a control; the close button and the footer actions do not.
- Everything rare goes to **"Mais opções"**, closed by default: tags, payee, start and end, months, weekend rule. It is a button with `aria-expanded`; the Tab order follows the visual order.
- "Mais opções" opens by itself when editing something that already uses one of those options, and remembers the state only until the app closes.
- Closed, the panel shows a summary line ("Internet · ~R$ 119,90 · todo mês, no dia 12"), so the user sees what will be saved without opening it.

## Height

- The open dialog fits in a **700 px tall window without scrolling**. If the content goes beyond that, the excess goes to "Mais opções", not to a scrollbar.
- When there is scrolling (shorter window, "Mais opções" open), the dialog body scrolls; title and footer stay fixed.
- The footer says what is missing instead of disabling silently: "Falta: nome e valor", through Dialog's `footerNote`.

## Recurrence is a sentence

- Repetition is not a form of dates, it is a sentence with selectable blanks: "Repete **todo mês**, no dia **12**". The fields of the sentence are inline selects and numbers.
- Below the sentence, a preview of the next five dates, with the weekday ("(era dom 05/04)" when the date was moved by a weekend). The preview confirms the sentence; it does not repeat what the sentence already says.

## One support line per field, one level of container

- **One support line per field**, at most (`fp-hint`, `ink-muted`, one short sentence). If a field needs two, the label is bad.
- **One level of container**: the dialog body is the container. Do not put a card, dashed box or `surface-sunken` background inside it, much less a box inside another. Group with space (`space-4` between fields, `space-6` between groups) and with section titles.
- Short labels in the user's vocabulary: "Quanto tem nela hoje? (opcional)", "Quanto deve hoje? (opcional)". Account types in a 4×2 grid with a short name; the full name goes in `aria-label` and `title`.

## The main amount

- The dialog's main amount is the MoneyInput field in size `lg`: the `fp-money` box (52px) with the number in `text-amount-lg` (30/36, 800). It is the number that stands out first in the dialog.
- Secondary amounts (the opening balance in the new account dialog, for example) stay in size `md`.
- A dialog has at most one `lg` amount.

## One focus ring

- A field shows **a single ring**: `fp-control` draws the ring on `:focus-within` and the control inside (input, select, textarea) does not add the generic outline. Two rings is a defect.

## Actions

- Every dismissible dialog shows `×` on the right of the header; `Esc` and `×` cancel through the same path (`beforeCancel` and close).
- Cancel (`quiet`) and the main action on the right, with verb and object, as in Dialog. A dialog with no pending action has no cancel button (see Dialog). Creation dialogs may add a discreet note on the left of the footer (`margin-right: auto` or `footerNote`).
- In the entry details, the reading shows "Saiu de" and "Foi para" for each part and in the totals; "Débito" and "Crédito" appear only after clicking "Editar partes" / "Dividir este gasto".
