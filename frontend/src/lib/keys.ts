// A spec is "ctrl+b", "ctrl+1", "?" or "shift+n": zero or more modifiers plus one key.

export interface KeySpec {
  ctrl: boolean;
  alt: boolean;
  /** Required only when the spec says "shift+": other specs ignore Shift ("?" already implies it). */
  shift: boolean;
  key: string;
}

export function parseSpec(spec: string): KeySpec {
  const parts = spec.toLowerCase().split("+");
  const key = parts.pop() ?? "";
  return { ctrl: parts.includes("ctrl"), alt: parts.includes("alt"), shift: parts.includes("shift"), key };
}

/**
 * Whether a keydown matches the spec. Cmd counts as Ctrl so shortcuts work on macOS.
 * Shift is only required when the spec asks for it ("ctrl+shift+l"): "?" already implies it.
 */
export function matches(event: KeyEvent, spec: KeySpec): boolean {
  const k = pressed(event);
  return k.ctrl === spec.ctrl && k.alt === spec.alt && (!spec.shift || !!event.shiftKey) && k.key === spec.key;
}

type KeyEvent = Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey"> &
  Partial<Pick<KeyboardEvent, "shiftKey" | "code" | "getModifierState">>;

/**
 * Ctrl, Alt and the key of a keydown. On layouts with AltGr (Ctrl+Alt on Windows), Chromium reports
 * Ctrl+Alt+N as the character AltGr types ("ñ") without Ctrl or Alt; the physical key is used then,
 * so Ctrl+Alt+N stays Ctrl+Alt+N whatever the layout.
 */
function pressed(event: KeyEvent): { ctrl: boolean; alt: boolean; key: string } {
  const physical = /^(?:Key([A-Z])|Digit(\d))$/.exec(event.code ?? "");
  if (physical && event.getModifierState?.("AltGraph")) {
    return { ctrl: true, alt: true, key: (physical[1] ?? physical[2]).toLowerCase() };
  }
  return { ctrl: event.ctrlKey || event.metaKey, alt: event.altKey, key: event.key.toLowerCase() };
}

const labels: Record<string, string> = { enter: "Enter", escape: "Esc", " ": "Espaço" };

/** Text for an `fp-kbd` hint: "ctrl+b" -> "Ctrl B". */
export function keyLabel(spec: string): string {
  return spec
    .split("+")
    .map((part) => labels[part] ?? (part.length === 1 ? part.toUpperCase() : part[0].toUpperCase() + part.slice(1)))
    .join(" ");
}

/** True when the event comes from a place where the user is typing. */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName);
}

// Keys that never become a shortcut: modifiers alone, keys the app and the browser need (focus,
// dialogs, forms) and keys that are not a key yet (a dead key of an accent).
const NOT_A_SHORTCUT = new Set([
  "control",
  "shift",
  "alt",
  "meta",
  "os",
  "escape",
  "tab",
  "enter",
  " ",
  "backspace",
  "dead",
  "process",
  "unidentified",
  "capslock",
  "numlock",
  "contextmenu",
]);

/**
 * The key spec of a keydown, for recording a shortcut, or null when it cannot be one. Shift is kept
 * for letters and named keys ("shift+n", "shift+f2") and dropped for symbols it produces ("?" is
 * already Shift+/). Cmd counts as Ctrl.
 */
export function specFromEvent(event: KeyEvent): string | null {
  const { ctrl, alt, key } = pressed(event);
  if (NOT_A_SHORTCUT.has(key) || key.includes("+")) return null;
  const parts: string[] = [];
  if (ctrl) parts.push("ctrl");
  if (alt) parts.push("alt");
  if (event.shiftKey && (/^[a-z]$/.test(key) || key.length > 1)) parts.push("shift");
  parts.push(key);
  return parts.join("+");
}
