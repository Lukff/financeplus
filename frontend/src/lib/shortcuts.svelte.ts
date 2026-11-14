import { untrack } from "svelte";
import { isTypingTarget, matches, parseSpec, type KeySpec } from "./keys";

export type ShortcutGroup = "general" | "navigation";

export interface Shortcut {
  /** Stable name of what it does: the command bar remembers recent picks by it. */
  id: string;
  /** Key spec, e.g. "ctrl+b" or "?". */
  keys: string;
  group: ShortcutGroup;
  /** Resolved lazily so the text follows the active locale. */
  label: () => string;
  run: () => void;
  /** Every shortcut is also a command of the bar, except the ones that open the bar itself. */
  bar?: false;
  /** Extra words that find it in the bar. */
  keywords?: () => string;
  /** Active only while this is true (a screen-specific key); otherwise the key keeps its browser meaning. */
  when?: () => boolean;
  /** A setting it toggles: listed under Configurações in the bar, with its current state. */
  checked?: () => boolean;
}

interface Entry extends Shortcut {
  spec: KeySpec;
}

/** Global keyboard shortcut registry. One window-level listener; `?` lists what is registered. */
class Shortcuts {
  // Replaced, never mutated: entries are plain objects and identity comparison must hold.
  list = $state.raw<Entry[]>([]);

  /**
   * Registers a shortcut and returns its unregister function. Safe to call inside an `$effect`:
   * reading the list here must not become a dependency of that effect.
   */
  register(shortcut: Shortcut): () => void {
    const entry = { ...shortcut, spec: parseSpec(shortcut.keys) };
    untrack(() => (this.list = [...this.list, entry]));
    return () => untrack(() => (this.list = this.list.filter((e) => e !== entry)));
  }

  /** Handles a keydown. Bare keys are ignored while the user is typing; chords always fire. */
  handle(event: KeyboardEvent) {
    if (event.defaultPrevented || event.isComposing) return;
    const typing = isTypingTarget(event.target);
    const entry = this.list.find((e) => matches(event, e.spec) && !(typing && !e.spec.ctrl && !e.spec.alt) && (e.when?.() ?? true));
    if (!entry) return;
    event.preventDefault();
    entry.run();
  }

  /** Starts listening on the window. Returns a cleanup. */
  listen(): () => void {
    const onKeydown = (event: KeyboardEvent) => this.handle(event);
    window.addEventListener("keydown", onKeydown);
    return () => window.removeEventListener("keydown", onKeydown);
  }
}

export const shortcuts = new Shortcuts();
