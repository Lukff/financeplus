import { parsePreference, resolveTheme, type ThemePreference } from "./theme";

const STORAGE_KEY = "financeplus.theme";

// Per-machine UI convenience only: storage can be blocked or empty, and the app must work without it.
function load(): ThemePreference {
  try {
    return parsePreference(localStorage.getItem(STORAGE_KEY));
  } catch {
    return "system";
  }
}

function save(preference: ThemePreference) {
  try {
    localStorage.setItem(STORAGE_KEY, preference);
  } catch {
    // ignore
  }
}

/** The theme the user chose: light, dark or follow the system. Remembered between runs. */
class ThemeState {
  preference = $state<ThemePreference>(load());

  set(preference: ThemePreference) {
    this.preference = preference;
    save(preference);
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
  const apply = () => {
    document.documentElement.dataset.theme = resolveTheme(preference, query.matches);
  };
  apply();
  if (preference !== "system") return () => {};
  query.addEventListener("change", apply);
  return () => query.removeEventListener("change", apply);
}
