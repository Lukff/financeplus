import { untrack } from "svelte";
import { isTypingTarget, keyLabel, matches, parseSpec, type KeySpec } from "./keys";
import { preferences } from "./preferences.svelte";
import { keysFor, parseOverrides, PREF_SHORTCUTS } from "./shortcutKeys";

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
  /** Its key cannot be changed (the shortcuts list itself). */
  fixed?: true;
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
  /** The default key spec (`keys` is the one in force). */
  defaultKeys: string;
  /** Null when the shortcut has no key. */
  spec: KeySpec | null;
}

/**
 * Global keyboard shortcut registry. One window-level listener; `?` lists what is registered. The key
 * of each shortcut is its default unless the livro's `shortcuts` preference changes it.
 */
class Shortcuts {
  // Replaced, never mutated: identity comparison must hold for unregister.
  #registered = $state.raw<Shortcut[]>([]);
  /** While true (a key is being recorded in Configurações) no shortcut runs. */
  paused = $state(false);

  /** Every shortcut with the key in force, in registration order. */
  readonly list: Entry[] = $derived.by(() => {
    const overrides = parseOverrides(preferences.get(PREF_SHORTCUTS));
    return this.#registered.map((s) => {
      const keys = s.fixed ? s.keys : keysFor(s.id, s.keys, overrides);
      return { ...s, defaultKeys: s.keys, keys, spec: keys ? parseSpec(keys) : null };
    });
  });

  /**
   * Registers a shortcut and returns its unregister function. Safe to call inside an `$effect`:
   * reading the list here must not become a dependency of that effect.
   */
  register(shortcut: Shortcut): () => void {
    untrack(() => (this.#registered = [...this.#registered, shortcut]));
    return () => untrack(() => (this.#registered = this.#registered.filter((e) => e !== shortcut)));
  }

  /** The `fp-kbd` text of a shortcut's key in force, or undefined when it has none (or is not registered). */
  hint(id: string): string | undefined {
    const keys = this.list.find((e) => e.id === id)?.keys;
    return keys ? keyLabel(keys) : undefined;
  }

  /**
   * Handles a keydown. Bare keys are ignored while the user is typing; chords always fire. When two
   * keys match (an "n" and a "shift+n" for Shift+N), the one that names Shift wins.
   */
  handle(event: KeyboardEvent) {
    if (event.defaultPrevented || event.isComposing || this.paused) return;
    const typing = isTypingTarget(event.target);
    const found = this.list.filter(
      (e) => e.spec && matches(event, e.spec) && !(typing && !e.spec.ctrl && !e.spec.alt) && (e.when?.() ?? true),
    );
    const entry = found.find((e) => e.spec?.shift) ?? found[0];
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
