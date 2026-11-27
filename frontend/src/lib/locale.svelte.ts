import { overwriteGetLocale } from "./paraglide/runtime";
import { DEFAULT_LOCALE, parseLocale, type AppLocale } from "./locale";
import { PREF_LOCALE } from "./preferences";
import { preferences } from "./preferences.svelte";

// The machine copy of the locale: the ledger picker runs before any ledger is open, so it shows the
// language last applied on this machine. The ledger's own preference is the one that counts.
export const MACHINE_LOCALE_KEY = "financeplus.locale";

function loadMachine(): AppLocale {
  try {
    return parseLocale(localStorage.getItem(MACHINE_LOCALE_KEY));
  } catch {
    return DEFAULT_LOCALE;
  }
}

function saveMachine(locale: AppLocale) {
  try {
    localStorage.setItem(MACHINE_LOCALE_KEY, locale);
  } catch {
    // Storage can be blocked or empty; the app works without it.
  }
}

/** The UI language the user chose: PT-BR or English. Stored in the ledger (its profile). */
class LocaleState {
  #machine = $state<AppLocale>(loadMachine());

  /** The open ledger's choice; without one (or before a ledger opens) the last one used on this machine. */
  get current(): AppLocale {
    const stored = preferences.get(PREF_LOCALE);
    return stored === undefined ? this.#machine : parseLocale(stored);
  }

  set(next: AppLocale) {
    this.#machine = next;
    saveMachine(next);
    void preferences.set(PREF_LOCALE, next);
  }

  /** Keeps the machine copy in step with what is applied, so the picker opens with the same language. */
  remember(next: AppLocale) {
    if (next === this.#machine) return;
    this.#machine = next;
    saveMachine(next);
  }
}

export const locale = new LocaleState();

overwriteGetLocale(() => locale.current);

/** Mirrors the active language into `<html lang>` and keeps the machine copy in sync; run inside `$effect`. */
export function initLocale() {
  const current = locale.current;
  locale.remember(current);
  document.documentElement.lang = current;
}
