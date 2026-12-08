<script lang="ts">
  import Link2 from "@lucide/svelte/icons/link-2";
  import Button from "$lib/components/Button.svelte";
  import { formatDate } from "$lib/format";
  import type { SideState } from "$lib/importTransfers";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    state: SideState;
    /** Name of the account that already has the other side. */
    account: string;
    date: string;
    description: string;
    /** Links or unlinks the line; without it the other side is only shown (the line is left out). */
    ontoggle?: () => void;
  }

  let { state, account, date, description, ontoggle }: Props = $props();

  const linked = $derived(state === "linked");
</script>

<span class="side" data-testid="transfer-side">
  <span class="found">
    <span class="fp-muted">{state === "offered" ? m.imp_side_offer({ account }) : m.imp_side_pair({ account })}</span>
    <strong class="fp-tnum">{formatDate(date)}</strong>
    {#if ontoggle}
      <Button variant={linked ? "soft" : "secondary"} size="sm" icon={Link2} aria-pressed={linked} onclick={ontoggle}>
        {linked ? m.imp_unlink() : m.imp_link()}
      </Button>
    {/if}
  </span>
  {#if description}<span class="fp-hint what" title={description}>“{description}”</span>{/if}
  {#if linked}<span class="fp-hint">{m.imp_link_hint({ account })}</span>
  {:else if state === "offered"}<span class="fp-hint">{m.imp_side_create_hint({ account })}</span>{/if}
</span>

<style>
  .side {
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
  .side > .fp-hint {
    line-height: 1rem;
  }
  .what {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
