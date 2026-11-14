<script lang="ts" module>
  export interface PaletteItem {
    id: string;
    label: string;
    /** Key spec of the item's own shortcut, shown at the end. */
    shortcut?: string;
    /** Text at the end instead of a shortcut (a state such as "Ligado"). */
    end?: string;
  }

  export interface PaletteSection<T extends PaletteItem = PaletteItem> {
    id: string;
    title: string;
    items: T[];
  }
</script>

<script lang="ts" generics="T extends PaletteItem">
  import { tick } from "svelte";
  import Search from "@lucide/svelte/icons/search";
  import { keyLabel } from "$lib/keys";
  import { m } from "$lib/paraglide/messages";
  import { highlight } from "$lib/tags";

  interface Props {
    open: boolean;
    /** The input text; the caller reads its mode from it. */
    value: string;
    sections: PaletteSection<T>[];
    /** The part of `value` to highlight in the labels. */
    term?: string;
    placeholder: string;
    /** Shown when there is nothing to list. */
    empty: string;
    /** Runs after the bar closed and focus went back to where it was. */
    onpick: (item: T) => void;
  }

  let { open = $bindable(), value = $bindable(), sections, term = "", placeholder, empty, onpick }: Props = $props();

  const uid = $props.id();
  const listId = `palette-list-${uid}`;
  const optionId = (index: number) => `palette-opt-${uid}-${index}`;

  let input = $state<HTMLInputElement>();
  let list = $state<HTMLElement>();
  let active = $state(0);
  let opener: HTMLElement | null = null;

  const items = $derived(sections.flatMap((s) => s.items));

  // Focus moves to the input on open and goes back to whoever had it on close.
  $effect(() => {
    if (!open) return;
    opener = document.activeElement as HTMLElement | null;
    tick().then(() => input?.focus());
    return () => restore();
  });

  // A new text or list starts again at the first item.
  $effect(() => {
    void value;
    void items;
    active = 0;
  });

  $effect(() => {
    if (!open) return;
    const el = list?.querySelector<HTMLElement>(`#${CSS.escape(optionId(active))}`);
    el?.scrollIntoView({ block: "nearest" });
  });

  function restore() {
    const target = opener;
    opener = null;
    if (target?.isConnected) target.focus();
  }

  function close() {
    restore();
    open = false;
  }

  function pick(item: T | undefined) {
    if (!item) return;
    close();
    onpick(item);
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (items.length) active = (active + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
    } else if (event.key === "Enter") {
      event.preventDefault();
      pick(items[active]);
    } else if (event.key === "Tab") {
      event.preventDefault(); // the bar is modal: focus stays in the input
    }
  }

  function onScrimMousedown(event: MouseEvent) {
    if (event.target === event.currentTarget) close();
  }
</script>

{#if open}
  <div class="fp-scrim backdrop" role="presentation" onmousedown={onScrimMousedown}>
    <div class="fp-palette" role="dialog" aria-modal="true" aria-label={m.cmdbar_label()} data-testid="command-bar">
      <div class="fp-palette-input">
        <Search class="fp-ico fp-ico--lg fp-muted" aria-hidden="true" />
        <input
          bind:this={input}
          bind:value
          {placeholder}
          role="combobox"
          aria-expanded={items.length > 0}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={items.length ? optionId(active) : undefined}
          aria-label={m.cmdbar_label()}
          autocomplete="off"
          spellcheck="false"
          {onkeydown}
        />
        <kbd class="fp-kbd">{keyLabel("escape")}</kbd>
      </div>
      <div class="fp-palette-list" id={listId} role="listbox" aria-label={m.cmdbar_label()} bind:this={list}>
        {#each sections as section (section.id)}
          {@const offset = items.indexOf(section.items[0])}
          <div class="fp-listhead" role="presentation">{section.title}</div>
          {#each section.items as item, i (item.id)}
            {@const index = offset + i}
            {@const parts = highlight(item.label, term)}
            <!-- svelte-ignore a11y_click_events_have_key_events (the input owns the keyboard) -->
            <div
              class="fp-option"
              role="option"
              id={optionId(index)}
              aria-selected={index === active}
              data-command={item.id}
              tabindex="-1"
              onmousemove={() => (active = index)}
              onclick={() => pick(item)}
            >
              <span>{parts.before}<mark>{parts.match}</mark>{parts.after}</span>
              {#if item.end}
                <span class="fp-option-end">{item.end}</span>
              {:else if item.shortcut}
                <span class="fp-option-end"><kbd class="fp-kbd">{keyLabel(item.shortcut)}</kbd></span>
              {/if}
            </div>
          {/each}
        {:else}
          {#if empty}<p class="fp-muted empty">{empty}</p>{/if}
        {/each}
        <div class="fp-listfoot" aria-hidden="true">
          <span>↑↓ {m.cmdbar_foot_move()}</span>
          <span>{keyLabel("enter")} {m.cmdbar_foot_run()}</span>
          <span>{keyLabel("escape")} {m.cmdbar_foot_close()}</span>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: var(--z-palette);
    align-items: flex-start;
    padding-top: var(--space-12);
  }
  /* The whole bar is the focused control: the input itself draws no ring. */
  .fp-palette-input input:focus-visible {
    outline: none;
  }
  .fp-palette-list {
    max-height: 60vh;
    overflow-y: auto;
  }
  .empty {
    margin: 0;
    padding: var(--space-3);
  }
</style>
