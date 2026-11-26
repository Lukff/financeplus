# UX5: Command bar

> Track archived from [`backlog.md`](../backlog.md). Stories UX5-S1 to UX5-S3 are done; verified by the user (26/11/2026). Story IDs (for example `UX5-S1`) stay valid.

One bar for commands and search, opened from any screen. Detailed with the user on 14/11/2026. The Pomar
`CommandPalette` page (today marked "planned") is the visual base; this track changes it from one mixed
list to two modes and updates the Pomar after approval.

**Shared decisions:**
- **One component, two modes.** Ctrl+K opens it in **command mode** (empty input, no prefix); "/" opens it
  in **search mode** (`/` typed in the input). Typing or deleting the `/` switches mode without closing the
  bar (changed from a `>` command prefix on 14/11/2026 at the user's request). "/"
  only opens the bar when focus is not in a text field.
- **Before typing,** each mode lists its own recent choices (last items picked in that mode), stored in
  the ledger like every personal preference (T13).
- Enter runs the highlighted item, arrows move, Esc closes and returns focus. Matching is case- and
  accent-insensitive (`textfold` rules, same as the rest of the app). All text through Paraglide.
- The shortcut registry that feeds the sidebar and the shortcuts dialog is the single source for screens
  and actions; the bar shows each action's own shortcut on the right. Ctrl+K and "/" are added to the
  shortcuts dialog when each mode ships.

### UX5-S1: Command bar with command mode (Ctrl+K)

**As a** user, **I want** to press Ctrl+K and type what I want to do **so that** I reach any screen,
action or setting without the mouse.

**Acceptance criteria:**
- [x] Ctrl+K opens the bar in command mode from any screen when no dialog is open; a second Ctrl+K or Esc
  closes it.
- [x] **Screens:** every sidebar screen ("Ir para …"), from the shortcut registry, plus Todos os lançamentos
  and Sincronização (only when sync is on).
- [x] **Actions:** new entry (Novo lançamento, Gastei / Recebi / Transferi), Importar extrato, Nova conta,
  Nova tag, Enviar / Receber (only when there is something to send or receive), Trocar de livro. "Paguei
  cartão" is left out: the quick entry has no such form (the statement pays from its own screen).
- [x] **Settings:** the content width toggles in place and shows Ligado/Desligado; the theme lists its three
  choices, marks the current one and applies a pick at once (three values, so no trip to Configurações).
- [x] Empty input shows the recent commands (`command_bar.recent`, eight per mode); with no history, the
  most common actions.
- [x] The `CommandPalette` component is in `DevComponents` and follows the Pomar (tokens, `fp-*`
  classes, no screen-local CSS).
- [x] The Pomar page is updated to the two-mode design (look approved by the user on 14/11/2026; the published view is updated separately).
- [x] Ctrl+K is listed in the shortcuts dialog; every registered shortcut is a command of the bar by
  construction (only `bar: false` leaves one out).
- [x] Vitest for ranking and mode parsing (`commands.test.ts`, recents in `preferences.test.ts`); E2E on the
  mock build (`command-bar.spec.ts`): open, filter, run an action, Nova conta / Nova tag, toggle a setting,
  Esc returns focus, the `/` prefix switches mode.

### UX5-S2: Search mode ("/")

**As a** user, **I want** to press "/" and type a name or an amount **so that** I find an account, tag,
payee or entry from anywhere.

**Acceptance criteria:**
- [x] "/" opens the bar in search mode with `/` typed (outside text fields, not over another dialog);
  deleting the `/` switches to command mode and typing it comes back.
- [x] Results grouped as Contas, Tags, Favorecidos, Lançamentos, at most five per group, with
  "Ver todos (n)" at the end of a group that has more.
- [x] **Contas** open the account register; **Tags** and **Favorecidos** open Todos os lançamentos filtered
  by that tag or payee. "Ver todos" of Contas, Tags and Favorecidos opens Contas, Organizar › Tags and
  Organizar › Favorecidos.
- [x] **Lançamentos** match description, notes and payee name; text that reads as an amount ("R$ 45",
  "45,90", "1.234,56") also matches the amount the entry moves. Picking one opens its account register on
  that day with the entry selected and focused; "Ver todos" opens Todos os lançamentos with the typed text
  (`?texto=`), whose text filter now also finds payees and amounts.
- [x] Entry search runs in Go (`RegisterService.All` with `text` and `amount`, five rows plus the total);
  only posted entries are searched, so there are no forecasts to label.
- [x] Empty input shows the recent picks of search mode (accounts, tags, payees; entries and "Ver todos"
  are not remembered), or a hint.
- [x] "/" is listed in the shortcuts dialog; the Pomar page shows search mode.
- [x] Go table tests for the query (payee text, amount, transfer, text or amount); Vitest for amount parsing
  and name matching; E2E on the mock build for accounts, tags, entries by text and by amount, "Ver todos"
  and nothing found. Payees are covered by the Go and unit tests only (the mock seed has no payees).

**Depends on:** UX5-S1.

### UX5-S3: Choose the keys of the shortcuts

**As a** user, **I want** to change the key of each shortcut in Configurações **so that** the app fits the
keys my hands already know. Requested 12/11/2026; detailed with the user on 14/11/2026.

**Decisions:**
- Every global shortcut can change except **?** (the shortcuts list, so it can always be found) and Esc
  (dialogs). The registry stays the single source: the shortcuts dialog, the command bar and the key hints
  on buttons (Novo lançamento N, Importar I, Recolher Ctrl B, the Ctrl F in the filters) show the key in force.
- The new key is **recorded**: "Alterar" waits for a key or combination, Esc cancels. Bare keys (letters,
  digits, "/") and combinations with Ctrl, Alt or Shift are accepted; a modifier alone is not a key.
- **Conflict:** a key already used by another shortcut shows "Já usada por …" with "Trocar", which gives
  the key to this one and leaves the other without a key (until a new one is chosen), or "Cancelar".
- Each changed shortcut has "Padrão"; "Restaurar todos" puts every key back. A shortcut may have no key.
- Stored in the livro as the preference `shortcuts` (only the changed ones, by shortcut id).

**Acceptance criteria:**
- [x] Configurações has a "Atalhos do teclado" card listing every shortcut with its key, grouped as in the
  shortcuts dialog, with "Alterar" (and "Padrão" when changed); **?** is listed as "Fixo".
- [x] Recording a key changes it at once; the old key stops working and the new one works.
- [x] A conflicting key asks first; "Trocar" leaves the other shortcut without a key. The key of **?** is
  refused ("é da lista de atalhos").
- [x] "Padrão" and "Restaurar todos" put the keys back.
- [x] Global shortcuts do not run while a key is being recorded.
- [x] Hints on buttons, the shortcuts dialog and the command bar show the key in force (none when empty).
  When "n" and "shift+n" both exist, Shift+N runs the one that names Shift.
- [x] Go and Vitest tests for the preference, key parsing from events and the overrides; E2E on the mock
  build (`shortcut-keys.spec.ts`): change, Esc, conflict and swap, reset, fixed key, kept after reopening.
