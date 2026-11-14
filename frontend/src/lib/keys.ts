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
export function matches(event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey"> & { shiftKey?: boolean }, spec: KeySpec): boolean {
  return (
    (event.ctrlKey || event.metaKey) === spec.ctrl &&
    event.altKey === spec.alt &&
    (!spec.shift || !!event.shiftKey) &&
    event.key.toLowerCase() === spec.key
  );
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
const NOT_A_SHORTCUT = new Set(["control", "shift", "alt", "meta", "os", "escape", "tab", "enter", " ", "backspace", "dead", "process", "unidentified", "capslock", "numlock", "contextmenu"]);

/**
 * The key spec of a keydown, for recording a shortcut, or null when it cannot be one. Shift is kept
 * for letters and named keys ("shift+n", "shift+f2") and dropped for symbols it produces ("?" is
 * already Shift+/). Cmd counts as Ctrl.
 */
export function specFromEvent(event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">): string | null {
  const key = event.key.toLowerCase();
  if (NOT_A_SHORTCUT.has(key) || key.includes("+")) return null;
  const parts: string[] = [];
  if (event.ctrlKey || event.metaKey) parts.push("ctrl");
  if (event.altKey) parts.push("alt");
  if (event.shiftKey && (/^[a-z]$/.test(key) || key.length > 1)) parts.push("shift");
  parts.push(key);
  return parts.join("+");
}
