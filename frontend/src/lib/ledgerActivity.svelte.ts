import { Events } from "@wailsio/runtime";
import { logFailure } from "./logFailure";
import { settler } from "./settle";

/** Emitted by the Go shell after every committed write (`db.OnWrite`). */
const LEDGER_CHANGED_EVENT = "financeplus:ledger-changed";
/** The mocked bindings have no shell: the mock services dispatch this DOM event after a write. */
export const MOCK_LEDGER_CHANGED_EVENT = "mock:ledger-changed";

/**
 * Counts the writes committed to the open ledger, whoever made them. Screens and badges that show
 * ledger data read `changes` in an effect to reload; no code that writes has to announce it.
 */
class LedgerActivity {
  changes = $state(0);
}

export const ledgerActivity = new LedgerActivity();

// Writes close together (a save and the preference it remembers, a loop of calls) become one
// change: screens reload once, 75 ms after the last of them and at most 500 ms after the first. Go
// emits each event on its own, so merging within one task would not be enough.
const bump = settler(() => ledgerActivity.changes++, 75, 500);
if (__MOCK_BINDINGS__) window.addEventListener(MOCK_LEDGER_CHANGED_EVENT, bump);
else Events.On(LEDGER_CHANGED_EVENT, bump);

/**
 * Keeps a ledger-wide figure (a badge, the sync state) fresh while a ledger is open: on every
 * screen change, every committed write and when the window comes back into focus (the sync folder
 * can change under the app). Call it while a component is being set up.
 */
export function keepFresh(refresh: () => Promise<unknown>, ledgerOpen: () => boolean, screen: () => unknown) {
  const run = () => void refresh().catch(logFailure);
  $effect(() => {
    void screen();
    void ledgerActivity.changes;
    if (ledgerOpen()) run();
  });
  $effect(() => {
    if (!ledgerOpen()) return;
    window.addEventListener("focus", run);
    return () => window.removeEventListener("focus", run);
  });
}
