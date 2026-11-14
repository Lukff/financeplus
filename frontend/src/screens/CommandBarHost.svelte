<script lang="ts">
  import CommandPalette, { type PaletteItem, type PaletteSection } from "$lib/components/CommandPalette.svelte";
  import { commandBar, SUGGESTED_COMMANDS, type ResolvedCommand } from "$lib/commandBar.svelte";
  import { parseInput, rankCommands, type CommandSection } from "$lib/commands";
  import { m } from "$lib/paraglide/messages";

  type Item = PaletteItem & { command: ResolvedCommand };

  const titles: Record<CommandSection["group"], () => string> = {
    actions: () => m.cmdbar_group_actions(),
    screens: () => m.cmdbar_group_screens(),
    settings: () => m.cmdbar_group_settings(),
    recent: () => m.cmdbar_group_recent(),
    suggested: () => m.cmdbar_group_suggested(),
  };

  const parsed = $derived(parseInput(commandBar.text));

  const sections = $derived.by((): PaletteSection<Item>[] => {
    if (!commandBar.open || parsed.mode !== "command") return [];
    const ranked = rankCommands(commandBar.commands(), parsed.term, commandBar.recent("command"), SUGGESTED_COMMANDS);
    return ranked.map((section) => ({
      id: section.group,
      title: titles[section.group](),
      items: section.items.map((command) => ({
        id: command.id,
        label: command.label,
        shortcut: command.shortcut,
        end: command.checked !== undefined ? (command.checked ? m.cmdbar_on() : m.cmdbar_off()) : command.current ? m.cmdbar_current() : undefined,
        command,
      })),
    }));
  });

  const empty = $derived(parsed.mode === "search" ? m.cmdbar_search_soon() : m.cmdbar_empty({ term: parsed.term }));
</script>

<CommandPalette
  bind:open={commandBar.open}
  bind:value={commandBar.text}
  {sections}
  term={parsed.term}
  placeholder={parsed.mode === "command" ? m.cmdbar_placeholder_command() : m.cmdbar_placeholder_search()}
  {empty}
  onpick={(item) => commandBar.run(item.command)}
/>
