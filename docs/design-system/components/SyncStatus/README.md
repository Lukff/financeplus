# SyncStatus

Indicator of the sync state of the open ledger, at the foot of the sidebar; it is a button that opens the details and the right action for the state.

**Markup:** `button.fp-sync.fp-sync--<state>` > `.fp-sync-ico` (Lucide icon) + `.fp-sync-text` (`strong` and `span`). In the collapsed bar, only `.fp-sync-ico` inside a round IconButton with the text in `aria-label`. Svelte: props `state` (`ok` | `local` | `newer` | `diverged` | `locked` | `off`), `detail`, `collapsed`; event `click`.

| State | Tone | Text | On click |
|---|---|---|---|
| `ok` | positive | "Sincronizado" · folder and time | Shows the last sync |
| `local` | warning | "Alterações locais" · "N mudanças" | Sends now |
| `newer` | forecast | "Versão mais nova na nuvem" | Downloads now (backs up first) |
| `diverged` | negative, outline | "Versões divergentes" | Opens the side-by-side choice (blocks editing) |
| `locked` | warning | "Em uso em outro computador" · name and time | Explains and offers to take over with confirmation |
| `off` | neutral | "Só neste computador" | Sets up sync |

- Icon and text always together; color is never the only clue.
- Divergence is the only state that interrupts: besides the indicator, it opens a Dialog.
