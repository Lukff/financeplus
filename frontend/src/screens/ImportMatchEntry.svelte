<script lang="ts">
  import Link2 from "@lucide/svelte/icons/link-2";
  import Button from "$lib/components/Button.svelte";
  import { formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    /** The entry the line looks like. */
    date: string;
    description: string;
    /** Whether the line is recorded as that entry. */
    matched: boolean;
    ontoggle: () => void;
  }

  let { date, description, matched, ontoggle }: Props = $props();
</script>

<span class="entry" data-testid="match-entry">
  <span class="found">
    <span class="fp-muted">{m.imp_match_offer()}</span>
    <strong class="fp-tnum">{formatDate(date)}</strong>
    <Button
      variant={matched ? "soft" : "secondary"}
      size="sm"
      icon={Link2}
      aria-pressed={matched}
      data-testid="match-toggle"
      onclick={ontoggle}
    >
      {matched ? m.imp_match_undo() : m.imp_match()}
    </Button>
  </span>
  {#if description}<span class="fp-hint what" title={description}>“{description}”</span>{/if}
  <span class="fp-hint">{matched ? m.imp_match_hint() : m.imp_possible_hint()}</span>
</span>

<style>
  .entry {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    width: 100%;
    min-width: 0;
  }
  .found {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
  }
  .what {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
