<script lang="ts">
  import type { ImportPlanLine } from "$bindings";
  import { untrack, type Snippet } from "svelte";
  import Button from "$lib/components/Button.svelte";
  import ReviewChoices from "$lib/components/ReviewChoices.svelte";
  import ReviewGroups, { type ReviewGroup, type ReviewGroupRow } from "$lib/components/ReviewGroups.svelte";
  import { formatCount, formatDate, formatMoney } from "$lib/format";
  import {
    flagsFor,
    hasChoice,
    importGroups,
    likelyTags,
    noChoice,
    outcomeKey,
    withChoice,
    type GroupChoice,
    type ImportGroup,
    type LineOutcome,
  } from "$lib/importGroups";
  import {
    offeredSuggestion,
    sameSet,
    withPayee,
    withSuggested,
    type Categorization,
    type LineAction,
    type PayeeChoice,
  } from "$lib/importing";
  import { isTransfer } from "$lib/importTransfers";
  import { m } from "$lib/paraglide/messages";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";

  interface Props {
    lines: ImportPlanLine[];
    order: number[];
    actions: Record<number, LineAction>;
    counterparts: Record<number, number>;
    payeeChoices: Record<number, PayeeChoice>;
    tagChoices: Record<number, number[]>;
    categories: Record<number, Categorization>;
    forecastChoices: Record<number, number>;
    currency: string;
    accountName: (id: number) => string;
    accounts: { value: number; label: string }[];
    onaccount: (line: ImportPlanLine, accountId: number) => void;
    /** Makes a transfer line ordinary again, as the user's own refusal of the transfer. */
    onordinary: (line: ImportPlanLine) => void;
    /** The line shown on its own, for `solo` to render. */
    loose?: number | null;
    solo?: Snippet;
  }

  let {
    lines,
    order,
    actions = $bindable(),
    counterparts,
    payeeChoices = $bindable(),
    tagChoices = $bindable(),
    categories,
    forecastChoices,
    currency,
    accountName,
    accounts,
    onaccount,
    onordinary,
    loose = $bindable(null),
    solo,
  }: Props = $props();

  let showImported = $state(false);
  /** What each reviewed line was accepted as: a later change to it asks for a new look. */
  let reviewed = $state.raw<ReadonlyMap<number, string>>(new Map());
  /** Each acceptance, with how to take its writes back. */
  let history = $state.raw<{ ids: number[]; back: (() => void)[] }[]>([]);
  let activeKey = $state("");
  let left = $state.raw<ReadonlySet<number>>(new Set());
  let choice = $state.raw<GroupChoice>(noChoice);
  let choiceBar = $state<ReviewChoices>();

  // A choice is for the group it was made in.
  $effect(() => {
    void activeKey;
    choice = noChoice;
  });

  const byIndex = $derived(new Map(lines.map((l) => [l.index, l])));
  const imported = $derived(lines.filter((l) => l.status === "duplicate"));

  const offeredFor = (line: ImportPlanLine) =>
    actions[line.index] === "create" && !isTransfer(counterparts, line.index)
      ? offeredSuggestion(categories[line.index] ?? line, tagChoices[line.index], tagState.tree)
      : 0;

  function outcomeOf(line: ImportPlanLine): LineOutcome {
    const action = actions[line.index];
    const counterpartId = action === "create" ? (counterparts[line.index] ?? 0) : 0;
    const chosen = action === "create" && !counterpartId ? (tagChoices[line.index] ?? []) : [];
    const offered = offeredFor(line);
    return { action, counterpartId, tagIds: offered ? withSuggested(chosen, offered, tagState.tree) : chosen };
  }

  /** The line with the group's choice. One that stops being a transfer gets its hidden tags back. */
  function chosenOutcome(line: ImportPlanLine): LineOutcome {
    const own = outcomeOf(line);
    const restored = choice.counterpartId === 0 && own.counterpartId > 0;
    return withChoice(restored ? { ...own, tagIds: tagChoices[line.index] ?? [] } : own, choice, tagState.tree);
  }

  function outcomeText(line: ImportPlanLine, outcome: LineOutcome): string {
    if (outcome.action === "skip") return m.imp_groups_out();
    if (outcome.action === "link") return m.imp_status_linked();
    if (outcome.action === "match") return m.imp_status_matched();
    if (outcome.counterpartId) return m.imp_groups_transfer({ account: accountName(outcome.counterpartId) });
    return forecastChoices[line.index] ? m.imp_groups_forecast() : "";
  }

  function row(line: ImportPlanLine, outcome: LineOutcome, group: ImportGroup, flag?: string): ReviewGroupRow {
    const ordinary = outcome.action === "create" && !outcome.counterpartId;
    const own = offeredFor(line);
    // A chosen tag of the same tree takes the suggestion's place.
    const offered = ordinary && outcome.tagIds.includes(own) ? own : 0;
    const payee =
      (ordinary &&
        reviewed.get(line.index) !== key(line, outcomeOf(line)) &&
        group.key === activeKey &&
        !left.has(line.index) &&
        choice.payee) ||
      payeeChoices[line.index]?.selection;
    const tags = outcome.tagIds.filter((id) => id !== offered).flatMap((id) => findTag(tagState.tree, id) ?? []);
    return {
      id: line.index,
      date: formatDate(line.date),
      description: line.description,
      detail: group.kind === "payee" && payee?.name === group.name ? undefined : payee?.name,
      tags,
      suggested: offered ? findTag(tagState.tree, offered) : undefined,
      outcome: outcomeText(line, outcome),
      flag,
      amount: formatMoney(line.amount, currency, { symbol: false, sign: true }),
      tone: outcome.action !== "create" || outcome.counterpartId ? "transfer" : line.amount > 0 ? "income" : undefined,
      done: reviewed.get(line.index) === key(line, outcomeOf(line)),
    };
  }

  function title(group: ImportGroup): string {
    switch (group.kind) {
      case "transfer":
        return m.imp_groups_transfer({ account: accountName(group.accountId) });
      case "possible_duplicate":
        return m.imp_filter_possible_duplicate();
      case "transfer_pair":
        return m.imp_filter_transfer_pair();
      case "loose":
        return m.imp_groups_loose();
      default:
        return group.name;
    }
  }

  const current = () => importGroups({ lines, order, counterparts, payeeChoices });
  /** The groups as they were when the loose ones opened: deciding a line there must not move it. */
  let held = $state.raw<ImportGroup[] | null>(null);
  $effect(() => {
    held = activeKey === "loose" && solo ? untrack(current) : null;
  });
  const grouped = $derived(held ?? current());
  const shown = $derived(grouped.find((g) => g.key === activeKey));
  const likely = $derived(shown ? likelyTags(shown.indices.map((i) => outcomeOf(byIndex.get(i)!))) : []);

  const groups = $derived<ReviewGroup[]>(
    grouped.map((group) => {
      // The shown group previews the user's choice on the lines it will apply to.
      const outcomes = new Map(
        group.indices.map((i) => {
          const line = byIndex.get(i)!;
          const own = outcomeOf(line);
          const chosen = group.key === activeKey && !left.has(i) && reviewed.get(i) !== key(line, own);
          return [i, chosen ? chosenOutcome(line) : own];
        }),
      );
      const flags = flagsFor(group.kind, outcomes);
      return {
        key: group.key,
        title: title(group),
        single: group.kind === "loose",
        rows: group.indices.map((i) => {
          const flag = flags.get(i);
          const label = flag && (flag === "empty" ? m.imp_tags_none() : m.imp_groups_different());
          return row(byIndex.get(i)!, outcomes.get(i)!, group, label);
        }),
      };
    }),
  );

  type Change = () => void;
  const key = (line: ImportPlanLine, outcome: LineOutcome) =>
    `${outcomeKey(outcome)}|${payeeChoices[line.index]?.selection?.name ?? ""}`;

  /** Writes one line as accepted and returns how to take it back, leaving later edits alone. */
  function write(line: ImportPlanLine, outcome: LineOutcome): Change[] {
    const id = line.index;
    const back: Change[] = [];
    if (actions[id] !== outcome.action) {
      const before = actions[id];
      actions = { ...actions, [id]: outcome.action };
      back.push(() => {
        if (actions[id] === outcome.action) actions = { ...actions, [id]: before };
      });
    }
    if (outcome.action !== "create") return back;
    const account = counterparts[id] ?? 0;
    if (account !== outcome.counterpartId) {
      if (outcome.counterpartId) onaccount(line, outcome.counterpartId);
      else onordinary(line);
      back.push(() => {
        if ((counterparts[id] ?? 0) === outcome.counterpartId) onaccount(line, account);
      });
    }
    if (outcome.counterpartId) return back;
    const payee = choice.payee;
    const previous = payeeChoices[id];
    if (payee && previous?.selection?.name !== payee.name) {
      // No new suggestions for this payee: the line becomes what its row showed.
      payeeChoices = withPayee(payeeChoices, id, payee);
      back.push(() => {
        if (payeeChoices[id]?.selection?.name !== payee.name) return;
        const next = { ...payeeChoices };
        if (previous) next[id] = previous;
        else delete next[id];
        payeeChoices = next;
      });
    }
    const before = tagChoices[id] ?? [];
    const after = [...outcome.tagIds];
    if (!sameSet(before, after)) {
      tagChoices = { ...tagChoices, [id]: after };
      back.push(() => {
        if (sameSet(tagChoices[id] ?? [], after)) tagChoices = { ...tagChoices, [id]: before };
      });
    }
    return back;
  }

  function accept(ids: number[]) {
    // Every outcome is read before the first write, which would change what the next line proposes.
    const planned = ids.map((id) => {
      const line = byIndex.get(id)!;
      return { line, outcome: chosenOutcome(line) };
    });
    const back = planned.flatMap(({ line, outcome }) => write(line, outcome));
    const accepted = new Map(reviewed);
    for (const { line } of planned) accepted.set(line.index, key(line, outcomeOf(line)));
    reviewed = accepted;
    history = [...history, { ids, back }];
    choice = noChoice;
  }

  function undo() {
    const last = history.at(-1);
    if (!last) return [];
    history = history.slice(0, -1);
    for (const change of [...last.back].reverse()) change();
    reviewed = new Map([...reviewed].filter(([id]) => !last.ids.includes(id)));
    return last.ids;
  }
</script>

{#if imported.length > 0}
  <div class="fp-muted" data-testid="groups-imported">
    <Button variant="quiet" size="sm" aria-expanded={showImported} onclick={() => (showImported = !showImported)}>
      {imported.length === 1
        ? m.imp_groups_imported_one()
        : m.imp_groups_imported({ count: formatCount(imported.length) })}
    </Button>
    {#if showImported}
      <ul>
        {#each imported as line (line.index)}
          <li>{formatDate(line.date)} · {line.description} · {formatMoney(line.amount, currency, { sign: true })}</li>
        {/each}
      </ul>
    {/if}
  </div>
{/if}
<ReviewGroups
  {groups}
  bind:activeKey
  bind:left
  bind:shownRow={loose}
  {solo}
  canUndo={history.length > 0}
  onaccept={accept}
  onundo={undo}
  choosing={hasChoice(choice)}
  onchoicekey={(name) => choiceBar?.key(name) ?? false}
>
  {#snippet choices()}
    {#key activeKey}
      <ReviewChoices
        bind:this={choiceBar}
        bind:choice
        {likely}
        accounts={accounts.map((a) => (a.value === 0 ? { ...a, label: m.imp_groups_account_none() } : a))}
      />
    {/key}
  {/snippet}
</ReviewGroups>
