# SidebarItem

Sidebar item, in two forms: full with icon and label, and collapsed with icon only. The user chooses, with the button at the foot of the bar or with Ctrl+B; no screen opens or closes the bar on its own, and the choice is remembered between sessions.

**Markup:** `a.fp-navitem` with an 18px Lucide icon and label; active with `aria-current="page"`; `.fp-count` counter at the end. Collapsed: `a.fp-navitem.fp-navitem--rail` with `aria-label` and `title`, and `.fp-dot` for a pending item. The full bar is `nav.fp-nav` (width `size-sidebar`), the collapsed one has `size-rail`. Top: `button.fp-ledger` with `.fp-avatar` shows the open ledger; right below, the primary new entry button. Svelte: `Sidebar.svelte` with props `collapsed`, `current`, `ledger`, `onswitch` and `ontoggle` (callbacks), `pending` (counts per item); `SidebarItem.svelte` with `href`, `icon`, `label`, `count`, `current`.

- **Six destinations**, in this order: "Início", "Contas", "Planejar", "Relatórios"; at the foot of the bar, separated from the daily-use ones, "Organizar" and "Configurações". "Planejar" gathers recurring bills, budget and suggestions; "Organizar" gathers tags, payees and rules. Switching ledgers is done only through the open ledger button, at the top (icon `chevrons-up-down`); there is no second switch item at the foot, which is left to SyncStatus.
- The name of the open ledger is always visible: in the top button (full) or in the round avatar, an `accent` IconButton with the profile's icon and color, see ProfileAvatar (collapsed, with the name in `title`). In both forms, clicking it closes the ledger and returns to the picker.
- Ctrl+1 to Ctrl+6 go straight to each item, in bar order, and do not change the form of the bar; Ctrl+B collapses and expands.
- The collapse and expand button stays at the foot of the bar, in both forms, icon only: full with `panel-left-close` and `aria-label` "Recolher barra lateral"; collapsed with `panel-left-open` and `aria-label` "Expandir barra lateral". The shortcut is in `title` ("Recolher barra lateral · Ctrl B"), never as visible text: it is a discreet control. Uses `aria-expanded`. It is the same action as the shortcut, and applies to every screen.
- The active item uses `accent-soft` and `accent-ink`; no colored bar on the edge.

## Import off the bar

"Importar extrato" is not a destination of the bar; it is a hidden screen with four doors, and the bar shows **"Contas"** marked while it is open:

1. **"Contas"**: the "Importar extrato" button with the shortcut `I` and, per account, "n a revisar" when there is a queue. The tab, the bar dot and the Home strip read the same count.
2. **Register of an account**: opens the importer already on that account.
3. **"Início"**: a strip when there is a review queue and, in a new ledger (there are accounts, all at zero, nothing in the month), an invitation to import.
4. **Dropping a file** on any screen (except the importer itself): "Solte para importar" appears, with "Escolher depois" as the default account.
