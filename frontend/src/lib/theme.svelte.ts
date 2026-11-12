import { parsePreference, resolveTheme, type ThemePreference } from "./theme";
import { PREF_THEME } from "./preferences";
import { MACHINE_THEME_KEY, preferences } from "./preferences.svelte";

// The machine copy of the theme: the ledger picker runs before any ledger is open, so it shows the
// theme last applied on this machine. The ledger's own preference is the one that counts.
function loadMachine(): ThemePreference {
  try {
    return parsePreference(localStorage.getItem(MACHINE_THEME_KEY));
  } catch {
    return "system";
  }
}

function saveMachine(preference: ThemePreference) {
  try {
    localStorage.setItem(MACHINE_THEME_KEY, preference);
  } catch {
    // Storage can be blocked or empty; the app works without it.
  }
}

/** The theme the user chose: light, dark or follow the system. Stored in the ledger (its profile). */
class ThemeState {
  #machine = $state<ThemePreference>(loadMachine());

  /** The open ledger's choice; without one (or before a ledger opens) the last one used on this machine. */
  get preference(): ThemePreference {
    const stored = preferences.get(PREF_THEME);
    return stored === undefined ? this.#machine : parsePreference(stored);
  }

  set(preference: ThemePreference) {
    this.#machine = preference;
    saveMachine(preference);
    void preferences.set(PREF_THEME, preference);
  }

  /** Keeps the machine copy in step with what is applied, so the picker opens with the same theme. */
  remember(preference: ThemePreference) {
    if (preference === this.#machine) return;
    this.#machine = preference;
    saveMachine(preference);
  }
}

export const theme = new ThemeState();

/**
 * Mirrors the chosen theme into `data-theme` on <html>. With "system" it follows the OS color
 * scheme and keeps it live. Run it inside `$effect` so a change of preference re-applies it;
 * it returns a cleanup.
 */
export function initTheme(): () => void {
  const query = window.matchMedia("(prefers-color-scheme: dark)");
  const preference = theme.preference;
  theme.remember(preference);
  const apply = () => {
    document.documentElement.dataset.theme = resolveTheme(preference, query.matches);
  };
  apply();
  if (preference !== "system") return () => {};
  query.addEventListener("change", apply);
  return () => query.removeEventListener("change", apply);
}
