<script lang="ts" module>
  export interface FilterPill {
    key: string;
    /** The filter and its value, written out ("Conta: Nubank", "Só sem tags"). */
    label: string;
    onremove: () => void;
  }
</script>

<script lang="ts">
  // Frequent filters stay in the row; the rest go in the "Filtros" panel and show as pills when on.
  import type { Snippet } from "svelte";
  import ListFilter from "@lucide/svelte/icons/list-filter";
  import X from "@lucide/svelte/icons/x";
  import { m } from "$lib/paraglide/messages";
  import Button from "./Button.svelte";

  interface Props {
    label: string;
    main: Snippet;
    more?: Snippet;
    pills?: FilterPill[];
    /** Shows "Limpar filtros". */
    filtered?: boolean;
    onclear?: () => void;
    end?: Snippet;
    testid?: string;
  }

  let { label, main, more, pills = [], filtered = false, onclear, end, testid }: Props = $props();

  let panel = $state<HTMLDetailsElement>();

  // Closing on the focusout of a press inside the panel crashes the WebView2 renderer: a press inside
  // keeps it open, a press outside closes it.
  let pressing = false;
  function onPress(event: PointerEvent) {
    if (!panel?.open) return;
    const target = event.target as Node;
    pressing = panel.contains(target);
    if (!pressing) panel.open = false;
  }
  function onRelease() {
    pressing = false;
  }
  function onLeave(event: FocusEvent) {
    if (pressing) return;
    if (panel?.open && !panel.contains(event.relatedTarget as Node | null)) panel.open = false;
  }
  // The panel opens towards the side with room, so it never leaves the window.
  let alignEnd = $state(false);
  function placePanel(event: MouseEvent) {
    const r = (event.currentTarget as HTMLElement).getBoundingClientRect();
    alignEnd = r.left + 420 > window.innerWidth - 8;
  }

  function onEscape(event: KeyboardEvent) {
    if (event.key === "Escape" && panel?.open) {
      event.stopPropagation();
      panel.open = false;
      panel.querySelector("summary")?.focus();
    }
  }
</script>

<svelte:window onpointerdown={onPress} onpointerup={onRelease} onpointercancel={onRelease} />

<div class="filterbar" role="group" aria-label={label} data-testid={testid}>
  <div class="row">
    {@render main()}
    {#if more}
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <details bind:this={panel} class="more" onfocusout={onLeave} onkeydown={onEscape}>
        <summary class="fp-btn fp-btn--secondary summary" data-testid="filter-more" onclick={placePanel}>
          <ListFilter class="fp-ico" aria-hidden="true" />
          {pills.length ? m.filter_bar_more_n({ count: String(pills.length) }) : m.filter_bar_more()}
        </summary>
        <div class={["fp-popover", "panel", alignEnd && "end-aligned"]} role="group" aria-label={m.filter_bar_panel()}>
          {@render more()}
        </div>
      </details>
    {/if}
    {#if end}<div class="end">{@render end()}</div>{/if}
  </div>
  {#if pills.length || filtered}
    <div class="pills" role="group" aria-label={m.filter_bar_active()}>
      {#each pills as p (p.key)}
        <span class="pill">
          <span class="pill-text">{p.label}</span>
          <button type="button" class="pill-x" aria-label={m.filter_bar_remove({ label: p.label })} onclick={p.onremove}>
            <X class="fp-ico fp-ico--sm" aria-hidden="true" />
          </button>
        </span>
      {/each}
      {#if filtered && onclear}
        <Button variant="quiet" size="sm" onclick={onclear}>{m.filter_bar_clear()}</Button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .filterbar {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-3);
  }
  .row > :global(.fp-field) {
    flex: 0 1 180px;
    min-width: 140px;
  }
  .row > :global(.grow) {
    flex: 1 1 220px;
    max-width: 360px;
  }
  .more {
    position: relative;
  }
  .summary {
    list-style: none;
  }
  .summary::-webkit-details-marker {
    display: none;
  }
  .panel {
    position: absolute;
    z-index: var(--z-popover);
    top: calc(100% + var(--space-1));
    left: 0;
    width: max-content;
    min-width: 280px;
    max-width: min(420px, 80vw);
    max-height: 420px;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    padding: var(--space-3);
  }
  .panel.end-aligned {
    left: auto;
    right: 0;
  }
  .end {
    margin-left: auto;
  }
  .pills {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .pill {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    height: var(--size-control-sm);
    padding: 0 var(--space-1) 0 var(--space-3);
    border-radius: var(--radius-pill);
    background: var(--accent-soft);
    color: var(--accent-ink);
  }
  .pill-text {
    max-width: 260px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pill-x {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    border: 0;
    border-radius: var(--radius-pill);
    background: transparent;
    color: inherit;
    cursor: pointer;
  }
  .pill-x:hover {
    background: var(--surface);
  }
</style>
