<script lang="ts">
  import type { ImportPlanLine } from "$bindings";
  import Button from "$lib/components/Button.svelte";
  import ReviewGroups, { type ReviewGroup, type ReviewGroupRow } from "$lib/components/ReviewGroups.svelte";
  import { formatCount, formatDate, formatMoney } from "$lib/format";
  import { flagsFor, importGroups, outcomeKey, type ImportGroup, type LineOutcome } from "$lib/importGroups";
  import {
    offeredSuggestion,
    sameSet,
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
  }

  let {
    lines,
    order,
    actions,
    counterparts,
    payeeChoices,
    tagChoices = $bindable(),
    categories,
    forecastChoices,
    currency,
    accountName,
  }: Props = $props();

  let showImported = $state(false);
  /** What each reviewed line was accepted as: a later change to it asks for a new look. */
  let reviewed = $state.raw<ReadonlyMap<number, string>>(new Map());
  /** Each acceptance, with the tags it replaced and the ones it put there. */
  let history = $state.raw<{ ids: number[]; tags: Record<number, { before: number[]; after: number[] }> }[]>([]);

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

  function outcomeText(line: ImportPlanLine, outcome: LineOutcome): string {
    if (outcome.action === "skip") return m.imp_groups_out();
    if (outcome.action === "link") return m.imp_status_linked();
    if (outcome.action === "match") return m.imp_status_matched();
    if (outcome.counterpartId) return m.imp_groups_transfer({ account: accountName(outcome.counterpartId) });
    return forecastChoices[line.index] ? m.imp_groups_forecast() : "";
  }

  function row(line: ImportPlanLine, outcome: LineOutcome, group: ImportGroup, flag?: string): ReviewGroupRow {
    const offered = offeredFor(line);
    const tags = outcome.tagIds.filter((id) => id !== offered).flatMap((id) => findTag(tagState.tree, id) ?? []);
    return {
      id: line.index,
      date: formatDate(line.date),
      description: line.description,
      detail: group.kind === "payee" ? undefined : payeeChoices[line.index]?.selection?.name,
      tags,
      suggested: offered ? findTag(tagState.tree, offered) : undefined,
      outcome: outcomeText(line, outcome),
      flag,
      amount: formatMoney(line.amount, currency, { symbol: false, sign: true }),
      tone: outcome.action !== "create" || outcome.counterpartId ? "transfer" : line.amount > 0 ? "income" : undefined,
      done: reviewed.get(line.index) === outcomeKey(outcome),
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

  const groups = $derived<ReviewGroup[]>(
    importGroups({ lines, order, counterparts, payeeChoices }).map((group) => {
      const outcomes = new Map(group.indices.map((i) => [i, outcomeOf(byIndex.get(i)!)]));
      const flags = flagsFor(group.kind, outcomes);
      return {
        key: group.key,
        title: title(group),
        rows: group.indices.map((i) => {
          const flag = flags.get(i);
          const label = flag && (flag === "empty" ? m.imp_tags_none() : m.imp_groups_different());
          return row(byIndex.get(i)!, outcomes.get(i)!, group, label);
        }),
      };
    }),
  );

  function accept(ids: number[]) {
    const touched: Record<number, { before: number[]; after: number[] }> = {};
    const next = { ...tagChoices };
    const accepted = new Map(reviewed);
    for (const id of ids) {
      const line = byIndex.get(id)!;
      const outcome = outcomeOf(line);
      accepted.set(id, outcomeKey(outcome));
      if (!offeredFor(line)) continue;
      touched[id] = { before: tagChoices[id] ?? [], after: [...outcome.tagIds] };
      next[id] = touched[id].after;
    }
    tagChoices = next;
    reviewed = accepted;
    history = [...history, { ids, tags: touched }];
  }

  function undo() {
    const last = history.at(-1);
    if (!last) return;
    history = history.slice(0, -1);
    const next = { ...tagChoices };
    // Tags edited since then are newer than the acceptance and stay.
    for (const [id, { before, after }] of Object.entries(last.tags))
      if (sameSet(next[Number(id)] ?? [], after)) next[Number(id)] = before;
    tagChoices = next;
    reviewed = new Map([...reviewed].filter(([id]) => !last.ids.includes(id)));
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
<ReviewGroups {groups} canUndo={history.length > 0} onaccept={accept} onundo={undo} />
