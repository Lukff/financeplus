<script lang="ts">
  import X from "@lucide/svelte/icons/x";
  import { m } from "$lib/paraglide/messages";
  import { chipClass, splitPath } from "$lib/tags";

  interface Props {
    /** A tag as the services return it (TagRef or TagNode). `colorSlot` is the effective slot. */
    tag: { name: string; path: string; colorSlot: number };
    /** Shows the parent path in a lighter weight before the name ("Casa › Mercado"). */
    showParent?: boolean;
    size?: "md" | "lg";
    /** When set, a small button at the end of the chip calls it (picker selections). */
    onremove?: () => void;
  }

  let { tag, showParent = true, size = "md", onremove }: Props = $props();

  const parts = $derived(splitPath(tag.path, tag.name));
</script>

<span class={["fp-chip", chipClass(tag.colorSlot), size === "lg" && "fp-chip--lg"]} title={tag.path}>
  {#if showParent && parts.parent}<span class="fp-chip-parent">{parts.parent} ›</span>{/if}
  <span>{tag.name}</span>
  {#if onremove}
    <button type="button" class="fp-chip-x" aria-label={m.tag_chip_remove({ name: tag.name })} onclick={onremove}>
      <X class="fp-ico fp-ico--sm" aria-hidden="true" />
    </button>
  {/if}
</span>
