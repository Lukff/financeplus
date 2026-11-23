import { untrack } from "svelte";
import type { Command, CommandGroup } from "./commands";
import { inputFor, parseInput } from "./commands";
import { PREF_COMMAND_RECENT, parseRecent, pushRecent, type CommandBarMode } from "./preferences";
import { preferences } from "./preferences.svelte";
import { shortcuts } from "./shortcuts.svelte";

/** A command the bar can list, resolved lazily so labels follow the locale and states stay live. */
export interface BarCommand {
  id: string;
  group: CommandGroup;
  label: () => string;
  keywords?: () => string;
  shortcut?: string;
  checked?: () => boolean;
  current?: () => boolean;
  /** Listed only while this is true (Enviar only when there is something to send). */
  available?: () => boolean;
  run: () => void;
}

/** A command resolved for one render: plain text, plus how to run it. */
export type ResolvedCommand = Command & { run: () => void };

/** Commands that open before anything was picked in command mode. */
export const SUGGESTED_COMMANDS: readonly string[] = ["entry.new", "entry.expense", "import", "account.new", "tag.new"];

/**
 * The command bar: one input, two modes. Its commands are every registered shortcut (except the
 * ones that open the bar) plus the commands registered here that have no key of their own.
 */
class CommandBar {
  open = $state(false);
  /** The input text; a leading ">" is command mode. */
  text = $state("");
  #extra = $state.raw<BarCommand[]>([]);

  get mode(): CommandBarMode {
    return parseInput(this.text).mode;
  }

  show(mode: CommandBarMode) {
    this.text = inputFor(mode, "");
    this.open = true;
  }

  /** The bar's own key again closes it; another mode's key switches to that mode. */
  toggle(mode: CommandBarMode) {
    if (this.open && this.mode === mode) this.open = false;
    else this.show(mode);
  }

  /** Registers a command without a shortcut; returns its unregister function (safe inside `$effect`). */
  register(command: BarCommand): () => void {
    untrack(() => (this.#extra = [...this.#extra, command]));
    return () => untrack(() => (this.#extra = this.#extra.filter((c) => c !== command)));
  }

  /** Every command available now, resolved. Shortcuts come first, in registry order. */
  commands(): ResolvedCommand[] {
    const fromKeys: BarCommand[] = shortcuts.list
      .filter((s) => s.bar !== false)
      .map((s) => ({
        id: s.id,
        group: s.checked ? "settings" : s.group === "navigation" ? "screens" : "actions",
        label: s.label,
        keywords: s.keywords,
        shortcut: s.keys || undefined,
        checked: s.checked,
        available: s.when,
        run: s.run,
      }));
    return [...fromKeys, ...this.#extra]
      .filter((c) => c.available?.() ?? true)
      .map((c) => ({
        id: c.id,
        group: c.group,
        label: c.label(),
        keywords: c.keywords?.(),
        shortcut: c.shortcut,
        checked: c.checked?.(),
        current: c.current?.(),
        run: c.run,
      }));
  }

  recent(mode: CommandBarMode): string[] {
    return parseRecent(preferences.get(PREF_COMMAND_RECENT), mode);
  }

  /**
   * Closes the bar, remembers the pick in the mode's recent list (unless `remember` is false: a
   * "Ver todos" or an entry, which the empty bar could not show again) and runs it.
   */
  run(item: { id: string; run: () => void }, remember = true) {
    const mode = this.mode;
    this.open = false;
    if (remember)
      void preferences.set(PREF_COMMAND_RECENT, pushRecent(preferences.get(PREF_COMMAND_RECENT), mode, item.id));
    item.run();
  }
}

export const commandBar = new CommandBar();
