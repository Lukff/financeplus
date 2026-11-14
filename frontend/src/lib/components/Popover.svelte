<script lang="ts">
  // A button that opens a panel below it (filters, view options, help). Built on <details> so keyboard and
  // screen readers work without extra code.
  import type { Snippet } from "svelte";

  interface Props {
    /** Content of the button. */
    trigger: Snippet;
    /** Classes of the button (an `fp-btn` variant, `fp-iconbtn`). */
    triggerClass?: string;
    /** Accessible name of the button when its content is only an icon. */
    triggerLabel?: string;
    /** Accessible name of the panel. */
    label: string;
    /** Panel role: "group" for controls, "note" for text. */
    role?: "group" | "note";
    width?: string;
    open?: boolean;
    testid?: string;
    children: Snippet;
  }

  let { trigger, triggerClass = "", triggerLabel, label, role = "group", width = "max-content", open = $bindable(false), testid, children }: Props = $props();

  let root = $state<HTMLDetailsElement>();
  let alignEnd = $state(false);

  // Closing on the focusout of a press inside the panel crashes the WebView2 renderer: a press inside
  // keeps it open, a press outside closes it.
  let pressing = false;
  function onPress(event: PointerEvent) {
    if (!root?.open) return;
    pressing = root.contains(event.target as Node);
    if (!pressing) open = false;
  }
  function onRelease() {
    pressing = false;
  }
  function onLeave(event: FocusEvent) {
    if (pressing) return;
    if (root?.open && !root.contains(event.relatedTarget as Node | null)) open = false;
  }
  function onEscape(event: KeyboardEvent) {
    if (event.key === "Escape" && root?.open) {
      event.stopPropagation();
      open = false;
      root.querySelector("summary")?.focus();
    }
  }
  // Opens towards the side with room, so the panel never leaves the window.
  function place(event: MouseEvent) {
    const r = (event.currentTarget as HTMLElement).getBoundingClientRect();
    alignEnd = r.left + 420 > window.innerWidth - 8;
  }
</script>

<svelte:window onpointerdown={onPress} onpointerup={onRelease} onpointercancel={onRelease} />

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<details bind:this={root} bind:open class="popover" onfocusout={onLeave} onkeydown={onEscape}>
  <summary class={["summary", triggerClass]} aria-label={triggerLabel} data-testid={testid} onclick={place}>{@render trigger()}</summary>
  <div class={["fp-popover", "panel", alignEnd && "end-aligned"]} {role} aria-label={label} style:width>
    {@render children()}
  </div>
</details>

<style>
  .popover {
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
    min-width: 260px;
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
</style>
