<script lang="ts">
  // Without a limit the bar scales to `largest`; with one it tracks progress and tone changes only near or over the limit with text.
  import type { Snippet } from "svelte";
  import { formatBRL } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { spendStatus } from "$lib/spendRow";
  import { tagColor } from "$lib/charts/chartColors";
  import Amount from "./Amount.svelte";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ExternalLink from "@lucide/svelte/icons/external-link";

  interface Props {
    label: string;
    /** Centavos spent. */
    value: number;
    /** The tag's limit for the period, or null. */
    limit?: number | null;
    /** The largest amount of the list (bar scale of rows without a limit). */
    largest: number;
    /** CSS colour of the dot and of a plain bar. */
    color?: string;
    /** Smaller row, for a subtag inside its parent. */
    sub?: boolean;
    onselect?: () => void;
    /** Where `onselect` leads, drawn at the end of the line: `drill` opens the tag (›), `register` the entries (↗). */
    leads?: "drill" | "register";
    /** Shown on hover and focus at the end of the line ("+ Definir limite"). */
    action?: Snippet;
    children?: Snippet;
    testid?: string;
    /** While another row is chosen: how much of this one is also in it (0: nothing). */
    shared?: number | null;
    /** Read after the row's label by screen readers. */
    description?: string;
    /** The pointer or the keyboard focus entered or left the row, its action included. */
    onactive?: (on: boolean) => void;
  }

  let {
    label,
    value,
    limit = null,
    largest,
    color = tagColor(1),
    sub = false,
    onselect,
    leads,
    action,
    children,
    testid,
    shared = null,
    description,
    onactive,
  }: Props = $props();

  const status = $derived(spendStatus(value, limit, largest));
  const uid = $props.id();
  const comparing = $derived(shared !== null);
  const sharedBar = $derived(shared && value > 0 ? status.bar * Math.min(1, Math.max(0, shared / value)) : 0);
  const spent = $derived(formatBRL(value));
  const limitText = $derived(limit ? formatBRL(limit) : "");
  const aria = $derived(
    status.state === "plain"
      ? m.spend_row_label_plain({ tag: label, spent })
      : status.state === "over"
        ? m.spend_row_label_over({ tag: label, spent, limit: limitText, over: formatBRL(status.over) })
        : status.state === "near"
          ? m.spend_row_label_near({ tag: label, spent, limit: limitText, left: formatBRL(status.remaining) })
          : m.spend_row_label_within({ tag: label, spent, limit: limitText, percent: status.percent }),
  );
</script>

{#snippet line()}
  <span class="top" aria-hidden="true">
    {#if !sub}<span class="dot" style:background={color}></span>{/if}
    <span class="name">{label}</span>
    <Amount
      {value}
      class="value"
      text={shared ? m.spend_row_shared({ shared: formatBRL(shared), total: spent }) : undefined}
    />
    {#if status.state === "over"}
      <span class="note note--over">{m.spend_row_over({ amount: formatBRL(status.over) })}</span>
    {:else if status.state === "near"}
      <span class="note note--near">{m.spend_row_left({ amount: formatBRL(status.remaining) })}</span>
    {:else if status.state === "within"}
      <span class="note">{m.spend_row_of({ limit: limitText })}</span>
    {:else if action}
      <span class="note"></span>
    {/if}
    {#if onselect && leads}
      <span class="leads">
        {#if leads === "drill"}<ChevronRight class="fp-ico fp-ico--sm" />{:else}<ExternalLink
            class="fp-ico fp-ico--sm"
          />{/if}
      </span>
    {/if}
  </span>
  {#if !sub}
    <span class={["track", status.state !== "plain" && "track--limit"]} aria-hidden="true">
      <span
        class={["fill", `fill--${status.state}`, comparing && "fill--dim"]}
        style:width="{status.bar}%"
        style:background={status.state === "plain" ? color : undefined}
      ></span>
      {#if sharedBar}
        <span
          class={["fill", "fill--shared", `fill--${status.state}`]}
          style:width="{sharedBar}%"
          style:background={status.state === "plain" ? color : undefined}
        ></span>
      {/if}
    </span>
  {/if}
{/snippet}

<div class={["spend", sub && "spend--sub"]} data-testid={testid} data-state={status.state}>
  <div
    class="head"
    role="presentation"
    onpointerenter={() => onactive?.(true)}
    onpointerleave={() => onactive?.(false)}
    onfocusin={() => onactive?.(true)}
    onfocusout={() => onactive?.(false)}
  >
    {#if onselect}
      <button
        type="button"
        class="row"
        aria-label={leads === "drill"
          ? m.spend_row_leads_drill({ row: aria })
          : leads === "register"
            ? m.spend_row_leads_register({ row: aria })
            : aria}
        aria-describedby={description === undefined ? undefined : `${uid}-description`}
        onclick={onselect}
        >{@render line()}</button
      >
      {#if description !== undefined}<span class="fp-sr" id="{uid}-description">{description}</span>{/if}
    {:else}
      <div class="row" role="group" aria-label={aria}>{@render line()}</div>
    {/if}
    {#if action}<span class="action">{@render action()}</span>{/if}
  </div>
  {#if children}<div class="subs">{@render children()}</div>{/if}
</div>

<style>
  .spend {
    display: flex;
    flex-direction: column;
    border-radius: var(--radius-md);
  }
  .head {
    position: relative;
    display: flex;
    align-items: center;
  }
  .row {
    display: flex;
    flex-direction: column;
    gap: 6px;
    flex: 1;
    min-width: 0;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--ink);
    font: inherit;
    text-align: left;
  }
  .spend--sub .row {
    padding: 4px 10px 4px 28px;
  }
  button.row {
    cursor: pointer;
  }
  button.row:hover {
    background: var(--surface-hover);
  }
  button.row:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  .top {
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
  }
  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    align-self: center;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.875rem;
    font-weight: 700;
  }
  .spend--sub .name {
    font-size: 0.8125rem;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .top :global(.value) {
    font-size: 0.8125rem;
    font-weight: 800;
  }
  .spend--sub .top :global(.value) {
    font-weight: 700;
  }
  .note {
    min-width: 92px;
    text-align: right;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--ink-muted);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .leads {
    align-self: center;
    display: inline-flex;
    color: var(--ink-muted);
  }
  .row:hover .leads,
  .row:focus-visible .leads {
    color: var(--accent-ink);
  }
  .note--near {
    font-weight: 700;
    color: var(--warning);
  }
  .note--over {
    font-weight: 700;
    color: var(--negative);
  }
  .track {
    position: relative;
    display: block;
    height: 6px;
    border-radius: var(--radius-pill);
    overflow: hidden;
  }
  .track--limit {
    background: var(--surface-sunken);
  }
  .fill {
    display: block;
    height: 100%;
    border-radius: var(--radius-pill);
  }
  .fill--dim {
    opacity: 0.3;
  }
  .fill--shared {
    position: absolute;
    inset: 0 auto 0 0;
  }
  .fill--within {
    background: var(--positive);
  }
  .fill--near {
    background: var(--warning);
  }
  .fill--over {
    background: var(--negative);
  }
  /* "+ Definir limite" only on hover and focus, like the row actions of ListRow. */
  .action {
    position: absolute;
    right: 10px;
    top: 6px;
    opacity: 0;
    transition: opacity 0.12s;
  }
  .spend:hover .action,
  .action:focus-within {
    opacity: 1;
  }
  @media (hover: none) {
    .action {
      opacity: 1;
    }
  }
  .subs {
    display: flex;
    flex-direction: column;
  }
</style>
