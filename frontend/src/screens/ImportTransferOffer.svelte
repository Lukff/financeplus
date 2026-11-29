<script lang="ts">
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import type { ImportPlanLine } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import { counterpartDirection } from "$lib/importTransfers";
  import { m } from "$lib/paraglide/messages";

  // How an ordinary review line becomes a transfer: the account the history offers, and the button
  // that opens the picker. The screen lays these parts out.
  interface Props {
    line: ImportPlanLine;
    /** The account the history offers, 0 for none. */
    offeredId: number;
    onaccept: (accountId: number) => void;
    onopen: () => void;
  }

  let { line, offeredId, onaccept, onopen }: Props = $props();

  const incoming = $derived(counterpartDirection(line.amount) === "from");
  const label = $derived(incoming ? m.entry_from_income() : m.entry_to());
  const offered = $derived(accountState.list.find((a) => a.id === offeredId));
</script>

{#if offered}
  <span class="suggest" data-testid="transfer-offer">
    <Badge tone="dashed">{m.imp_suggestion_label()}</Badge>
    <span>{label}: <strong>{displayName(offered)}</strong></span>
    <Button
      variant="secondary"
      size="sm"
      aria-label={m.imp_transfer_suggestion_accept_aria({
        account: displayName(offered),
        description: line.description,
      })}
      onclick={() => onaccept(offeredId)}
    >
      {m.imp_suggestion_accept()}
    </Button>
    <span class="fp-muted hint">{m.imp_transfer_suggestion_why()}</span>
  </span>
{/if}
<span class="linkrow">
  <Button
    variant="quiet"
    size="sm"
    icon={ArrowLeftRight}
    aria-label={m.imp_counterpart_open_aria({ description: line.description })}
    onclick={onopen}
  >
    {incoming ? m.imp_counterpart_open_from() : m.imp_counterpart_open_to()}
  </Button>
</span>
