# CommandPalette

A single bar for commands and search, opened from any screen: Ctrl+K opens it in command mode (the default, empty field), "/" opens it in search mode (with `/` in the field). Typing or erasing the `/` switches mode without closing.

**Markup:** `.fp-scrim` (aligned to the top, `z-palette`) > `.fp-palette[role=dialog]` > `.fp-palette-input` (icon, `input[role=combobox]`, kbd Esc) + `.fp-palette-list[role=listbox]` with a `.fp-listhead` per group, `.fp-option` and `.fp-listfoot`. The field draws no focus ring: the whole bar is the control. Svelte: props `open` and `value` (bind), `sections` (groups with items `{id, label, shortcut?, end?}`), `term` (what to highlight), `placeholder`, `empty`, callback `onpick`.

- **Command mode:** groups "Ações", "Telas", "Configurações". Every shortcut key is also a command, with the shortcut on the right so the user learns to skip the bar. An on/off setting shows "Ligado"/"Desligado" and toggles immediately; a choice among a few values (theme) marks the current one with "Atual".
- **Search mode:** groups "Contas" (with the balance on the right), "Tags" (by path, "Casa > Mercado"), "Favorecidos" and "Lançamentos" (date and amount on the right), at most five per group, with "Ver todos (n)" at the end. A text that reads as an amount ("45,90", "R$ 45") also finds the entry of that amount. Entries and "Ver todos" do not go into the recents.
- Before typing, each mode lists the items last picked in it (or suggestions, with no history).
- Each typed word has to start a word of the label, ignoring case and accents; the matched part is in `mark`.
- ↑↓ navigates, Enter runs, Esc closes and returns focus. Ctrl+K does not open on top of another dialog.
- Local, instant search, with no visible wait.
