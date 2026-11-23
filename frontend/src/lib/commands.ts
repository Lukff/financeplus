// The pure part of the command bar: which mode the input is in, and how commands are matched and
// ordered. The bar itself (commandBar.svelte.ts) builds the commands and runs them.

import type { CommandBarMode } from "./preferences";
import { fold } from "./tags";

export type CommandGroup = "actions" | "screens" | "settings";
/** Display order of the groups once the user types. */
export const COMMAND_GROUPS: readonly CommandGroup[] = ["actions", "screens", "settings"];

export interface Command {
  /** Stable across sessions: the recent list stores it. */
  id: string;
  group: CommandGroup;
  label: string;
  /** Extra words that find it, not shown. */
  keywords?: string;
  /** Key spec of its own shortcut ("g", "ctrl+1"), shown so the user learns to skip the bar. */
  shortcut?: string;
  /** For a setting that toggles: whether it is on now. */
  checked?: boolean;
  /** For one choice of a setting with several values: whether it is the one in force. */
  current?: boolean;
}

export interface CommandSection<C extends Command = Command> {
  group: CommandGroup | "recent" | "suggested";
  items: C[];
}

const SEARCH_PREFIX = "/";

/** The mode the input text is in: a leading "/" means search, anything else is a command. */
export function parseInput(text: string): { mode: CommandBarMode; term: string } {
  if (text.startsWith(SEARCH_PREFIX)) return { mode: "search", term: text.slice(1).trim() };
  return { mode: "command", term: text.trim() };
}

/** The input text that opens `mode` with `term` typed. */
export function inputFor(mode: CommandBarMode, term: string): string {
  return mode === "search" ? `${SEARCH_PREFIX}${term}` : term;
}

const words = (text: string) =>
  fold(text)
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);

/** 0 when it does not match; higher is better. Every typed word must start a word of the label or keywords. */
export function scoreText(text: string, keywords: string, term: string): number {
  const typed = words(term);
  if (!typed.length) return 0;
  const label = words(text);
  const all = [...label, ...words(keywords)];
  if (!typed.every((t) => all.some((w) => w.startsWith(t)))) return 0;
  if (label[0]?.startsWith(typed[0])) return 3;
  return typed.every((t) => label.some((w) => w.startsWith(t))) ? 2 : 1;
}

/**
 * The sections to show. Before typing: the recent picks that still exist, or the suggested ones
 * when there are none. After typing: the matches grouped in COMMAND_GROUPS order, best first and
 * otherwise in registry order.
 */
export function rankCommands<C extends Command>(
  commands: readonly C[],
  term: string,
  recent: readonly string[],
  suggested: readonly string[],
): CommandSection<C>[] {
  const byId = new Map(commands.map((c) => [c.id, c]));
  if (!term.trim()) {
    const pick = (ids: readonly string[]) => ids.map((id) => byId.get(id)).filter((c): c is C => !!c);
    const recentItems = pick(recent);
    if (recentItems.length) return [{ group: "recent", items: recentItems }];
    const suggestedItems = pick(suggested);
    return suggestedItems.length ? [{ group: "suggested", items: suggestedItems }] : [];
  }
  const scored = commands
    .map((c, i) => ({ c, i, s: scoreText(c.label, c.keywords ?? "", term) }))
    .filter((x) => x.s > 0);
  return COMMAND_GROUPS.flatMap((group) => {
    const items = scored
      .filter((x) => x.c.group === group)
      .sort((a, b) => b.s - a.s || a.i - b.i)
      .map((x) => x.c);
    return items.length ? [{ group, items }] : [];
  });
}
