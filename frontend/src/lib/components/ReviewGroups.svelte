<script lang="ts" module>
  export interface ReviewGroupTag {
    id: number;
    name: string;
    path: string;
    colorSlot: number;
  }

  export interface ReviewGroupRow {
    id: number;
    date: string;
    description: string;
    /** A second line under the description, such as the payee in a group that mixes them. */
    detail?: string;
    tags: ReviewGroupTag[];
    /** A tag accepting the row adds, shown apart from the ones it already has. */
    suggested?: ReviewGroupTag;
    /** What the row becomes when tags do not say it, such as a transfer or not being imported. */
    outcome?: string;
    /** Why the row stands out from the others of its group. */
    flag?: string;
    amount: string;
    tone?: "income" | "transfer";
    done: boolean;
  }

  export interface ReviewGroup {
    key: string;
    title: string;
    rows: ReviewGroupRow[];
    /** Rows with nothing in common: shown and accepted one at a time. */
    single?: boolean;
  }
</script>

<script lang="ts">
  import type { Snippet } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import Undo from "@lucide/svelte/icons/undo-2";
  import { tick } from "svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import { formatCount } from "$lib/format";
  import { isTypingTarget } from "$lib/keys";
  import { m } from "$lib/paraglide/messages";
  import { clampIndex } from "$lib/selection";

  interface Props {
    groups: ReviewGroup[];
    canUndo?: boolean;
    /** The checked, not yet reviewed rows of the shown group. */
    onaccept: (ids: number[]) => void;
    /** Takes the last acceptance back and says which rows it had. */
    onundo?: () => number[];
    /** The shown group. */
    activeKey?: string;
    /** The rows the user left out of their group. */
    left?: ReadonlySet<number>;
    /** The user's own choice for the group, between its title and its rows. */
    choices?: Snippet;
    /** The accept button applies a choice instead of the proposals. */
    choosing?: boolean;
    /** Keys the choices take; true when it handled one. */
    onchoicekey?: (key: string) => boolean;
    /** The row a `single` group shows, null in the others. */
    shownRow?: number | null;
    /** Renders `shownRow` with its own controls. */
    solo?: Snippet;
  }

  let {
    groups,
    canUndo = false,
    onaccept,
    onundo,
    activeKey = $bindable(""),
    left = $bindable(new Set<number>()),
    choices,
    choosing = false,
    onchoicekey,
    shownRow = $bindable(null),
    solo,
  }: Props = $props();

  let cursor = $state(0);
  let root = $state<HTMLElement>();

  const at = $derived(
    Math.max(
      0,
      groups.findIndex((g) => g.key === activeKey),
    ),
  );
  const group = $derived(groups[at]);
  const pending = (g: ReviewGroup) => g.rows.filter((r) => !r.done);
  const shown = $derived(group?.single ? group.rows[Math.min(cursor, group.rows.length - 1)] : undefined);
  const accepting = $derived(
    !group ? [] : shown ? (shown.done ? [] : [shown]) : pending(group).filter((r) => !left.has(r.id)),
  );

  $effect(() => {
    shownRow = shown?.id ?? null;
  });
  const total = $derived(groups.reduce((n, g) => n + g.rows.length, 0));
  const done = $derived(total - groups.reduce((n, g) => n + pending(g).length, 0));

  // The shown group is held by key, so edits that reorder the list do not swap it.
  $effect(() => {
    if (group && activeKey !== group.key) {
      activeKey = group.key;
      cursor = 0;
    }
  });

  const firstPending = (g: ReviewGroup) =>
    Math.max(
      0,
      g.rows.findIndex((r) => !r.done),
    );

  // In a short window the card ends below the fold: working on it brings it up, once it has laid out.
  async function reveal() {
    await tick();
    root?.scrollIntoView({ block: "nearest" });
  }

  // One at a time, the row that came back is the one to show.
  function undo() {
    const ids = onundo?.() ?? [];
    const back = group?.single ? group.rows.findIndex((r) => ids.includes(r.id)) : -1;
    if (back >= 0) cursor = back;
  }

  async function show(index: number) {
    const next = groups[clampIndex(index, 0, groups.length)];
    if (!next) return;
    activeKey = next.key;
    cursor = next.single ? firstPending(next) : 0;
    root?.focus({ preventScroll: true });
    await tick();
    root?.querySelector<HTMLElement>('[aria-current="true"]')?.scrollIntoView({ block: "nearest" });
    reveal();
  }

  function accept() {
    if (!group || accepting.length === 0) return;
    const ids = accepting.map((r) => r.id);
    // The group stays put while it has rows left out; otherwise the next one with work opens.
    const stays = pending(group).length > ids.length;
    const after = [...groups.slice(at + 1), ...groups.slice(0, at)].find((g) => pending(g).length > 0);
    activeKey = stays || !after ? group.key : after.key;
    // One at a time, the next row to decide takes the place of this one.
    const later = group.rows.findIndex((r, i) => i > cursor && !r.done);
    if (!stays) cursor = after?.single ? firstPending(after) : 0;
    else if (!group.single) cursor = 0;
    else cursor = later >= 0 ? later : group.rows.findIndex((r) => !r.done && r.id !== ids[0]);
    onaccept(ids);
    root?.focus({ preventScroll: true });
    reveal();
  }

  function toggle(id: number) {
    const next = new Set(left);
    if (!next.delete(id)) next.add(id);
    left = next;
  }

  async function move(by: number) {
    if (!group) return;
    cursor = clampIndex(cursor, by, group.rows.length);
    await tick();
    root?.querySelector<HTMLElement>('[data-cursor="true"]')?.scrollIntoView({ block: "nearest" });
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || !group) return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    // A button keeps its own Enter and Space, and a checkbox its Space.
    if (target?.matches("button") && (event.key === "Enter" || event.key === " ")) return;
    if (target?.matches("input[type=checkbox]") && event.key === " ") return;
    // A radio keeps the keys that move and pick among its siblings.
    if (target?.matches("input[type=radio]") && (event.key.startsWith("Arrow") || event.key === " ")) return;
    // A search field or a list of the choices keeps every key.
    if (isTypingTarget(target) && !target?.matches("input[type=checkbox], input[type=radio]")) return;
    const key = event.key.toLowerCase();
    const row = group.rows[cursor];
    if (key === "enter") {
      // A held key must not run through the groups.
      if (!event.repeat) accept();
    } else if (key === " ") {
      if (row && !row.done && !group.single) toggle(row.id);
    } else if (key === "arrowdown" || key === "j") move(1);
    else if (key === "arrowup" || key === "k") move(-1);
    else if (key === "arrowright") show(at + 1);
    else if (key === "arrowleft") show(at - 1);
    else if ((key === "z" || key === "backspace") && canUndo) undo();
    else if (!onchoicekey?.(key)) return;
    event.preventDefault();
    event.stopPropagation();
  }
</script>

<!-- The whole view takes the keys, so it is one focus stop of its own besides its controls. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="groups" role="region" aria-label={m.imp_groups_label()} tabindex="0" bind:this={root} {onkeydown}>
  <div class="top">
    <span class="fp-muted" role="status" data-testid="groups-progress">
      {m.imp_groups_progress({ done: formatCount(done), total: formatCount(total) })}
    </span>
    <Button variant="quiet" size="sm" disabled={!canUndo} onclick={undo}>
      <Undo class="fp-ico" aria-hidden="true" />{m.imp_groups_undo()}
    </Button>
  </div>

  {#if group}
    <div class="split">
      <ul class="rail" aria-label={m.imp_groups_list()}>
        {#each groups as g, i (g.key)}
          {@const open = pending(g).length}
          <li>
            <button type="button" class="item" aria-current={i === at} onclick={() => show(i)}>
              <span class="name" title={g.title}>{g.title}</span>
              {#if open > 0}
                <span class="fp-ftab-n">{formatCount(open)}</span>
              {:else}
                <Check class="fp-ico" aria-label={m.imp_groups_reviewed()} />
              {/if}
            </button>
          </li>
        {/each}
      </ul>

      <section class="fp-card panel" aria-label={group.title}>
        <div class="head">
          <h3 class="fp-card-title">
            {group.title}
            {#if shown}
              <span class="fp-muted fp-tnum">
                {m.imp_groups_position({ no: formatCount(cursor + 1), count: formatCount(group.rows.length) })}
              </span>
            {/if}
          </h3>
          <Button variant="primary" disabled={accepting.length === 0} onclick={accept}>
            {shown
              ? shown.done
                ? m.imp_groups_reviewed()
                : m.imp_groups_accept_next()
              : pending(group).length === 0
                ? m.imp_groups_reviewed()
                : accepting.length === 0
                  ? m.imp_groups_accept_none()
                  : choosing
                    ? accepting.length === 1
                      ? m.imp_groups_apply_one()
                      : m.imp_groups_apply({ count: formatCount(accepting.length) })
                    : accepting.length === 1
                      ? m.imp_groups_accept_one()
                      : m.imp_groups_accept({ count: formatCount(accepting.length) })}
          </Button>
        </div>
        {#if shown}
          <div class="solo">{@render solo?.()}</div>
          <p class="fp-muted hint">{m.imp_groups_keys_single()}</p>
        {:else}
          {@render choices?.()}
          <ul class="rows" aria-label={m.imp_groups_rows()}>
            {#each group.rows as row, i (row.id)}
              <li
                class={["row", row.flag && !row.done && "flagged"]}
                data-cursor={i === cursor}
                data-testid="group-row"
              >
                {#if row.done}
                  <Check class="fp-ico" aria-label={m.imp_groups_reviewed()} />
                {:else}
                  <input
                    type="checkbox"
                    checked={!left.has(row.id)}
                    aria-label={m.imp_groups_include_aria({ description: row.description })}
                    onchange={() => toggle(row.id)}
                  />
                {/if}
                <span class="desc">
                  <span class="dtext" title={row.description}>
                    <span class="fp-muted fp-tnum">{row.date}</span>
                    <strong>{row.description}</strong>
                  </span>
                  <span class="becomes">
                    {#if row.detail}<span class="fp-muted">{row.detail}</span>{/if}
                    {#each row.tags as tag (tag.id)}<TagChip {tag} />{/each}
                    {#if row.suggested}
                      <Badge tone="dashed">{m.imp_suggestion_label()}</Badge>
                      <TagChip tag={row.suggested} />
                    {/if}
                    {#if row.outcome}<span class="fp-muted">{row.outcome}</span>{/if}
                    {#if row.flag}<Badge tone="warning">{row.flag}</Badge>{/if}
                  </span>
                </span>
                <Amount class="fp-num" tone={row.tone} text={row.amount} />
              </li>
            {/each}
          </ul>
          <p class="fp-muted hint">{m.imp_groups_keys()}</p>
        {/if}
      </section>
    </div>
  {/if}
</div>

<style>
  .groups {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    /* Clear of the screen's sticky review bar. */
    scroll-margin-top: calc(var(--space-8) * 2);
  }
  .top,
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .split {
    display: grid;
    grid-template-columns: minmax(8rem, 12rem) minmax(0, 1fr);
    gap: var(--space-3);
    align-items: start;
  }
  /* Both columns scroll inside themselves, so the actions stay on screen with the rows. */
  .rail,
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow-y: auto;
  }
  .rail {
    max-height: max(7rem, calc(100vh - 21rem));
  }
  .rows {
    max-height: max(7rem, calc(100vh - 31rem));
  }
  .item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    width: 100%;
    padding: var(--space-2);
    border: 0;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .item[aria-current="true"] {
    background: var(--accent-soft);
  }
  .name,
  .dtext {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .panel {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    min-width: 0;
  }
  .head h3,
  .hint {
    margin: 0;
  }
  /* The line lays itself out by the room of the card, as the table does by the room of the screen. */
  .solo {
    container: imp / inline-size;
    max-height: max(10rem, calc(100vh - 15rem));
    overflow-y: auto;
  }
  /* No key acts while a field is open, so the hint gives its room to the rows. */
  /* `.field` is the wrapper of an open field in the choices. */
  .panel:has(:global(.field)) .hint {
    display: none;
  }
  .row {
    display: grid;
    grid-template-columns: 1.25rem minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2);
    border-radius: var(--radius-md);
  }
  .row.flagged {
    background: var(--warning-soft);
  }
  .groups:focus-within .row[data-cursor="true"] {
    background: var(--accent-soft);
  }
  .desc {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .becomes {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
  }
  /* A chip moves to the next line before its name is cut. */
  .becomes > :global(*) {
    flex-shrink: 0;
    max-width: 100%;
  }
</style>
