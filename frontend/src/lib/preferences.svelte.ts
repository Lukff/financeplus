import { PreferenceService } from "$bindings";
import { errorMessage } from "./errors";
import { PREF_CONTENT_WIDTH, PREF_LAST_ACCOUNTS, PREF_PAY_FROM, PREF_THEME, planMigration } from "./preferences";
import { syncStatus } from "./sync.svelte";
import { toasts } from "./toasts.svelte";

// Legacy per-machine storage keys read once to backfill a ledger that has no value yet; the theme
// key stays as the machine copy used by the ledger picker.
export const MACHINE_THEME_KEY = "financeplus.theme";
const LEGACY_WIDTH_KEY = "financeplus.contentWidth";
const LEGACY_PAY_FROM = "financeplus.payFrom.";
const legacyLastAccountsKey = (ledgerId: string) => `financeplus.ledger.${ledgerId}.lastAccounts`;

/** Older per-machine values: the preference key, where they sit in storage, and the text. */
function legacyEntries(ledgerId: string): { key: string; storageKey: string; value: string }[] {
  const out: { key: string; storageKey: string; value: string }[] = [];
  try {
    const add = (key: string, storageKey: string) => {
      const value = localStorage.getItem(storageKey);
      if (value !== null) out.push({ key, storageKey, value });
    };
    add(PREF_THEME, MACHINE_THEME_KEY);
    add(PREF_CONTENT_WIDTH, LEGACY_WIDTH_KEY);
    add(PREF_LAST_ACCOUNTS, legacyLastAccountsKey(ledgerId));
    for (let i = 0; i < localStorage.length; i++) {
      const storageKey = localStorage.key(i);
      if (storageKey?.startsWith(LEGACY_PAY_FROM))
        add(PREF_PAY_FROM + storageKey.slice(LEGACY_PAY_FROM.length), storageKey);
    }
  } catch {
    // No storage: nothing to migrate.
  }
  return out;
}

/**
 * The personal preferences of the open ledger (its profile): loaded when a ledger opens, written
 * through the PreferenceService. A preference never set is absent from `values`; each store
 * decides its default.
 */
class PreferencesState {
  values = $state.raw<Record<string, string>>({});
  /** True once the open ledger's preferences are in (writes are only sent after that). */
  loaded = $state(false);
  #generation = 0;

  get(key: string): string | undefined {
    return this.values[key];
  }

  /** Reads the open ledger's preferences, then copies this machine's older values it lacks. */
  async load(ledgerId: string) {
    const generation = ++this.#generation;
    let stored: Record<string, string>;
    try {
      stored = ((await PreferenceService.All()) ?? {}) as Record<string, string>;
    } catch {
      return; // defaults apply; the screens still work
    }
    if (generation !== this.#generation) return;
    this.values = stored;
    this.loaded = true;
    await this.#migrate(ledgerId, stored, generation);
  }

  async #migrate(ledgerId: string, stored: Record<string, string>, generation: number) {
    const legacy = legacyEntries(ledgerId);
    const plan = planMigration(stored, Object.fromEntries(legacy.map((e) => [e.key, e.value])));
    for (const { key, storageKey } of legacy) {
      if (generation !== this.#generation) return;
      const wanted = plan[key];
      try {
        if (wanted !== undefined) {
          const saved = await PreferenceService.Set(key, wanted);
          if (generation !== this.#generation) return;
          this.values = { ...this.values, [key]: saved };
        }
        // Copied (or the ledger already had its own, or the value was unusable): the old one is done.
        if (storageKey !== MACHINE_THEME_KEY) localStorage.removeItem(storageKey);
      } catch {
        // Try again the next time a ledger opens.
      }
    }
  }

  /** Forgets the ledger's values (it closed or another is opening). */
  reset() {
    this.#generation++;
    this.values = {};
    this.loaded = false;
  }

  /** Stores one preference in the ledger. The screen updates at once; a refusal puts it back. */
  async set(key: string, value: string) {
    if (!this.loaded || this.values[key] === value) return;
    const previous = this.values[key];
    const generation = this.#generation;
    this.values = { ...this.values, [key]: value };
    try {
      const saved = await PreferenceService.Set(key, value);
      if (generation !== this.#generation) return; // another ledger opened meanwhile: not its value
      this.values = { ...this.values, [key]: saved };
      // A preference syncs but writes quietly (no ledger-changed event): refresh "changes to send".
      void syncStatus.refresh();
    } catch (error) {
      if (generation !== this.#generation) return;
      const back = { ...this.values };
      if (previous === undefined) delete back[key];
      else back[key] = previous;
      this.values = back;
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }
}

export const preferences = new PreferencesState();
