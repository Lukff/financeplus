<script module lang="ts">
  import type { LucideIcon } from "@lucide/svelte";

  export interface MenuItem {
    /** What the item says. */
    label: string;
    /** Accessible name when the visible label alone is not enough ("Excluir o lançamento Café"). It must start with the label. */
    ariaLabel?: string;
    icon?: LucideIcon;
    /** `negative` is for deletion: it goes last, after a separator. */
    tone?: "default" | "negative";
    onselect: () => void;
  }
</script>

<script lang="ts">
  import { tick } from "svelte";
  import Ellipsis from "@lucide/svelte/icons/ellipsis";
  import { menuPlacement, nextMenuIndex } from "$lib/menuNav";

  interface Props {
    /** Accessible name of the "⋯" button, naming the row ("Mais ações: Aluguel"). */
    label: string;
    items: MenuItem[];
    disabled?: boolean;
  }

  let { label, items, disabled = false }: Props = $props();

  const uid = $props.id();
  const menuId = `menu-${uid}`;

  let open = $state(false);
  let root = $state<HTMLElement>();
  let button = $state<HTMLButtonElement>();
  let popup = $state<HTMLElement>();
  let pos = $state<{ top: number; left: number } | null>(null);

  // Deletion goes last, after a separator, whatever order the caller listed.
  const ordered = $derived([...items.filter((i) => i.tone !== "negative"), ...items.filter((i) => i.tone === "negative")]);
  const firstNegative = $derived(ordered.findIndex((i) => i.tone === "negative"));

  function entries(): HTMLElement[] {
    return popup ? Array.from(popup.querySelectorAll<HTMLElement>('[role="menuitem"]')) : [];
  }

  function focusAt(index: number) {
    entries()[index]?.focus({ preventScroll: true });
  }

  async function show(at: "first" | "last") {
    if (disabled || open) return;
    pos = null;
    open = true;
    await tick();
    if (!popup || !button) return;
    popup.showPopover();
    const box = popup.getBoundingClientRect();
    pos = menuPlacement(button.getBoundingClientRect(), { width: box.width, height: box.height }, { width: window.innerWidth, height: window.innerHeight });
    // Hidden elements cannot take focus: wait for the placement to show the popup.
    await tick();
    focusAt(at === "first" ? 0 : entries().length - 1);
  }

  function hide(restoreFocus: boolean) {
    if (!open) return;
    open = false;
    pos = null;
    if (restoreFocus) button?.focus();
  }

  function onTriggerKey(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      show(event.key === "ArrowDown" ? "first" : "last");
    }
  }

  function onKey(event: KeyboardEvent) {
    if (!open) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      hide(true);
      return;
    }
    if (event.key === "Tab") {
      // Leaves the menu: the focus goes back to the button so that Tab continues from there.
      hide(true);
      return;
    }
    const current = entries().indexOf(document.activeElement as HTMLElement);
    const next = nextMenuIndex(event.key, current, entries().length);
    if (next !== null) {
      event.preventDefault();
      focusAt(next);
    }
  }

  function select(item: MenuItem) {
    // Focus first, so that a dialog opened by the item returns the focus to the "⋯" button.
    hide(true);
    item.onselect();
  }

  // Pressing the mouse on something that cannot take focus (the gap between items, the separator)
  // moves the focus to nothing for a moment. Closing the menu from that focusout, with the button still
  // down inside it, crashes the Edge WebView2 renderer (see ReportFilterBar). So the menu never closes
  // from focusout: a press outside closes it right there, and a press inside leaves it alone.
  $effect(() => {
    if (!open) return;
    const onPress = (event: PointerEvent) => {
      if (!root?.contains(event.target as Node)) hide(false);
    };
    const onAway = () => hide(false);
    window.addEventListener("pointerdown", onPress, true);
    window.addEventListener("resize", onAway);
    window.addEventListener("scroll", onAway, true);
    return () => {
      window.removeEventListener("pointerdown", onPress, true);
      window.removeEventListener("resize", onAway);
      window.removeEventListener("scroll", onAway, true);
    };
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="menu" bind:this={root} onkeydown={onKey}>
  <button
    bind:this={button}
    type="button"
    class="fp-iconbtn fp-iconbtn--sm"
    aria-label={label}
    title={label}
    aria-haspopup="menu"
    aria-expanded={open}
    aria-controls={open ? menuId : undefined}
    {disabled}
    onclick={() => (open ? hide(true) : show("first"))}
    onkeydown={onTriggerKey}
  >
    <Ellipsis class="fp-ico" aria-hidden="true" />
  </button>
  {#if open}
    <!-- The popover keeps the menu above any scroll container or stacking context of the row. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_interactive_supports_focus -->
    <div
      bind:this={popup}
      id={menuId}
      popover="manual"
      role="menu"
      aria-label={label}
      class="fp-popover popup"
      style:top={pos ? `${pos.top}px` : "0"}
      style:left={pos ? `${pos.left}px` : "0"}
      style:visibility={pos ? "visible" : "hidden"}
      onmousedown={(event) => event.preventDefault()}
    >
      {#each ordered as item, index (item.label)}
        {#if index === firstNegative && index > 0}<hr class="sep" />{/if}
        <button
          type="button"
          role="menuitem"
          tabindex="-1"
          class={["item", item.tone === "negative" && "negative"]}
          aria-label={item.ariaLabel}
          onclick={() => select(item)}
        >
          {#if item.icon}<item.icon class="fp-ico" aria-hidden="true" />{/if}
          {item.label}
        </button>
      {/each}
    </div>
  {/if}
</span>

<style>
  .menu {
    display: inline-flex;
  }
  .popup {
    position: fixed;
    inset: auto;
    margin: 0;
    border: 0;
    min-width: 200px;
    width: max-content;
    max-width: calc(100vw - 16px);
    display: flex;
    flex-direction: column;
    gap: 2px;
    overflow: visible;
    color: var(--ink);
  }
  .item {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--ink);
    font: inherit;
    font-size: 13px;
    text-align: left;
    cursor: pointer;
  }
  .item:hover,
  .item:focus-visible {
    background: var(--surface-hover);
  }
  .item:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: -2px;
  }
  .item.negative {
    color: var(--negative);
  }
  .item.negative:hover,
  .item.negative:focus-visible {
    background: var(--negative-soft);
  }
  .sep {
    height: 1px;
    margin: 4px 2px;
    border: 0;
    background: var(--line);
  }
</style>
