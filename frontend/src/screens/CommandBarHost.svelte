<script lang="ts">
  import CommandPalette, { type PaletteItem, type PaletteSection } from "$lib/components/CommandPalette.svelte";
  import { commandBar, SUGGESTED_COMMANDS } from "$lib/commandBar.svelte";
  import { parseInput, rankCommands, type CommandSection } from "$lib/commands";
  import { accountState } from "$lib/accounts.svelte";
  import { allEntriesPath } from "$lib/allEntries";
  import { barSearch } from "$lib/barSearch.svelte";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { registerPath } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import { searchGroups, type SearchGroup } from "$lib/search";
  import { flattenTags } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";

  type Item = PaletteItem & { run: () => void; remember: boolean };

  const titles: Record<CommandSection["group"], () => string> = {
    actions: () => m.cmdbar_group_actions(),
    screens: () => m.cmdbar_group_screens(),
    settings: () => m.cmdbar_group_settings(),
    recent: () => m.cmdbar_group_recent(),
    suggested: () => m.cmdbar_group_suggested(),
  };

  const parsed = $derived(parseInput(commandBar.text));
  const searching = $derived(commandBar.open && parsed.mode === "search");

  const commandSections = $derived.by((): PaletteSection<Item>[] => {
    if (!commandBar.open || parsed.mode !== "command") return [];
    const ranked = rankCommands(commandBar.commands(), parsed.term, commandBar.recent("command"), SUGGESTED_COMMANDS);
    return ranked.map((section) => ({
      id: section.group,
      title: titles[section.group](),
      items: section.items.map((command) => ({
        id: command.id,
        label: command.label,
        shortcut: command.shortcut,
        end:
          command.checked !== undefined
            ? command.checked
              ? m.cmdbar_on()
              : m.cmdbar_off()
            : command.current
              ? m.cmdbar_current()
              : undefined,
        run: command.run,
        remember: true,
      })),
    }));
  });

  // Search mode: what can be found by name, as bar items that open their place.
  // Ids carry their kind ("account:3"): the recent list of search mode stores them.
  const go = (path: string) => () => router.go(path);

  const accounts = $derived<Item[]>(
    accountState.list
      .filter((a) => (a.type === "asset" || a.type === "liability") && !a.root && !a.placeholder && !a.hidden)
      .map((a) => ({
        id: `account:${a.id}`,
        label: a.name,
        end: formatBRL(a.total),
        run: go(registerPath(a.id)),
        remember: true,
      })),
  );
  const tags = $derived<Item[]>(
    flattenTags(tagState.tree)
      .filter((f) => !f.tag.hidden)
      .map(({ tag }) => ({
        id: `tag:${tag.id}`,
        label: tag.path,
        run: go(allEntriesPath({ tagId: tag.id })),
        remember: true,
      })),
  );
  const payees = $derived<Item[]>(
    barSearch.payees.map((p) => ({
      id: `payee:${p.id}`,
      label: p.name,
      run: go(allEntriesPath({ payeeId: p.id })),
      remember: true,
    })),
  );

  $effect(() => {
    if (searching) void barSearch.prepare();
  });

  // Entries are matched in Go; ask after a short pause in typing.
  $effect(() => {
    if (!searching) return;
    const term = parsed.term;
    const timer = setTimeout(() => void barSearch.query(term), 120);
    return () => clearTimeout(timer);
  });

  function group(id: string, title: string, found: SearchGroup<Item>, seeAll: string): PaletteSection<Item>[] {
    if (!found.items.length) return [];
    const items = [...found.items];
    if (found.more > 0) {
      items.push({
        id: `more:${id}`,
        label: m.cmdbar_see_all({ count: String(found.items.length + found.more) }),
        run: go(seeAll),
        remember: false,
      });
    }
    return [{ id, title, items }];
  }

  const searchSections = $derived.by((): PaletteSection<Item>[] => {
    if (!searching) return [];
    const lists = { accounts, tags, payees };
    const term = parsed.term;
    if (!term) {
      const all = new Map([...lists.accounts, ...lists.tags, ...lists.payees].map((x) => [x.id, x]));
      const items = commandBar.recent("search").flatMap((id) => all.get(id) ?? []);
      return items.length ? [{ id: "recent", title: m.cmdbar_group_recent(), items }] : [];
    }
    const found = searchGroups(lists, term);
    const entries: Item[] = barSearch.entries.map((e) => {
      const account = e.accountIds?.[0];
      return {
        id: `entry:${e.transactionId}`,
        label: e.description || e.payee?.name || formatDate(e.date),
        end: `${formatDate(e.date)} · ${formatBRL(e.amount)}`,
        run: go(
          account
            ? registerPath(account, { from: e.date, to: e.date, transactionId: e.transactionId })
            : allEntriesPath({ text: term }),
        ),
        remember: false,
      };
    });
    return [
      ...group("accounts", m.cmdbar_group_accounts(), found.accounts, "/contas"),
      ...group("tags", m.cmdbar_group_tags(), found.tags, "/organizar"),
      ...group("payees", m.cmdbar_group_payees(), found.payees, "/organizar?aba=favorecidos"),
      ...group(
        "entries",
        m.cmdbar_group_entries(),
        { items: entries, more: Math.max(0, barSearch.entryTotal - entries.length) },
        allEntriesPath({ text: term }),
      ),
    ];
  });

  const empty = $derived(
    parsed.mode === "command"
      ? m.cmdbar_empty({ term: parsed.term })
      : !parsed.term
        ? m.cmdbar_search_hint()
        : barSearch.answered === parsed.term
          ? m.cmdbar_search_empty({ term: parsed.term })
          : "",
  );
</script>

<CommandPalette
  bind:open={commandBar.open}
  bind:value={commandBar.text}
  sections={parsed.mode === "command" ? commandSections : searchSections}
  term={parsed.term}
  placeholder={parsed.mode === "command" ? m.cmdbar_placeholder_command() : m.cmdbar_placeholder_search()}
  {empty}
  onpick={(item) => commandBar.run(item, item.remember)}
/>
