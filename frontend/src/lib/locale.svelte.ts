import { ComputerService } from "$bindings";
import { errorMessage } from "./errors";
import { logFailure } from "./logFailure";
import { overwriteGetLocale } from "./paraglide/runtime";
import { DEFAULT_LOCALE, parseLocale, profileLocale, type AppLocale } from "./locale";
import { PREF_LOCALE, PREF_LOCALE_OVERRIDE } from "./preferences";
import { preferences } from "./preferences.svelte";
import { toasts } from "./toasts.svelte";

// A copy of the computer's language for the first paint, before the shell answers.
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

/** The UI language: the computer's, unless the open profile chose its own. */
class LocaleState {
  #computer = $state<AppLocale>(loadMachine());
  /** True once the computer's language is known. */
  ready = $state(false);

  get computer(): AppLocale {
    return this.#computer;
  }

  /** The open profile's own language; null when it follows the computer or none is open. */
  get profile(): AppLocale | null {
    return profileLocale(this.#computer, preferences.get(PREF_LOCALE_OVERRIDE), preferences.get(PREF_LOCALE));
  }

  get current(): AppLocale {
    return this.profile ?? this.#computer;
  }

  /** Reads the computer's language; without one, the last applied here becomes it. */
  async load() {
    try {
      const stored = await ComputerService.Locale();
      if (stored) this.#apply(parseLocale(stored));
      else await ComputerService.SetLocale(this.#computer);
      this.ready = true;
    } catch (error) {
      logFailure(error);
    }
  }

  async setComputer(next: AppLocale) {
    const previous = this.#computer;
    this.#apply(next);
    try {
      await ComputerService.SetLocale(next);
      this.ready = true;
    } catch (error) {
      this.#apply(previous);
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  setProfile(next: AppLocale | null) {
    void preferences.set(PREF_LOCALE_OVERRIDE, next ?? "off");
  }

  /** Changes whichever language is on screen. */
  set(next: AppLocale) {
    if (this.profile) this.setProfile(next);
    else void this.setComputer(next);
  }

  #apply(next: AppLocale) {
    this.#computer = next;
    saveMachine(next);
  }
}

export const locale = new LocaleState();

overwriteGetLocale(() => locale.current);

/** Mirrors the active language into `<html lang>`; run inside `$effect`. */
export function initLocale() {
  document.documentElement.lang = locale.current;
}

// One attempt per opened ledger: a refused write would otherwise set this off again and again.
let adopted = false;

/** Records once what an older ledger's language means on this computer; run inside `$effect`. */
export function adoptEarlierLocale() {
  if (!preferences.loaded) {
    adopted = false;
    return;
  }
  const earlier = preferences.get(PREF_LOCALE);
  if (!locale.ready || adopted) return;
  if (earlier === undefined || preferences.get(PREF_LOCALE_OVERRIDE) !== undefined) return;
  adopted = true;
  locale.setProfile(locale.profile);
}
