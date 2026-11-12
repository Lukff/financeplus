// Pure key-spec helpers behind the shortcut registry.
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
