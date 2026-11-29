<script lang="ts">
  import type { ImportPlanLine } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Select, { type SelectOption } from "$lib/components/Select.svelte";
  import { ruleText } from "$lib/importing";
  import { counterpartDirection } from "$lib/importTransfers";
  import { m } from "$lib/paraglide/messages";
  import ImportLineAmounts from "./ImportLineAmounts.svelte";
  import RuleOffer from "./RuleOffer.svelte";

  // A review line that is a transfer, or is becoming one: the screen lays these parts out.
  interface Props {
    line: ImportPlanLine;
    /** The other account, 0 while none is chosen. */
    accountId: number;
    /** The account picker is open. */
    editing: boolean;
    options: SelectOption[];
    /** The imported account's currency; another one asks for the amount in it. */
    currency: string;
    amount: number | null;
    /** The rule that filled in the account, "" when none did. */
    ruleName: string;
    /** Offers a rule that always makes this line's transfer. */
    offering: boolean;
    /** Says what a transfer gives up; left out when the other side is shown instead. */
    hint: boolean;
    onchoose: (accountId: number) => void;
    onedit: () => void;
    oncancel: () => void;
    onremove: () => void;
    onamount: (value: number | null) => void;
    oncreaterule: () => void;
    ondismissrule: () => void;
  }

  let {
    line,
    accountId,
    editing,
    options,
    currency,
    amount,
    ruleName,
    offering,
    hint,
    onchoose,
    onedit,
    oncancel,
    onremove,
    onamount,
    oncreaterule,
    ondismissrule,
  }: Props = $props();

  const incoming = $derived(counterpartDirection(line.amount) === "from");
  const label = $derived(incoming ? m.entry_from_income() : m.entry_to());
  const account = $derived(accountState.list.find((a) => a.id === accountId));
  const name = $derived(account ? displayName(account) : "");
  const question = $derived(
    incoming
      ? m.imp_transfer_rule_offer_from({ text: ruleText(line), account: name })
      : m.imp_transfer_rule_offer_to({ text: ruleText(line), account: name }),
  );
</script>

<span class="counterpart" data-testid="counterpart">
  {#if editing}
    <span class="cpfield">
      <Select {label} {options} bind:value={() => accountId, (value) => onchoose(Number(value))} />
    </span>
    <Button variant="quiet" size="sm" onclick={oncancel}>{m.imp_counterpart_cancel()}</Button>
  {:else}
    <span class="fp-muted">{label}:</span>
    <strong class="pname" data-testid="counterpart-name">{name}</strong>
    {#if ruleName}<Badge data-testid="counterpart-origin">{m.imp_tags_from_rule({ names: ruleName })}</Badge>{/if}
    <Badge tone="info">{m.imp_counterpart_badge()}</Badge>
    <Button
      variant="quiet"
      size="sm"
      aria-label={m.imp_counterpart_change_aria({ description: line.description })}
      onclick={onedit}
    >
      {m.imp_counterpart_change()}
    </Button>
    <Button
      variant="quiet"
      size="sm"
      aria-label={m.imp_counterpart_remove_aria({ description: line.description })}
      onclick={onremove}
    >
      {m.imp_counterpart_remove()}
    </Button>
  {/if}
</span>
{#if account}
  {#if account.currency !== currency}
    <ImportLineAmounts kind="counterpart" currency={account.currency} value={amount} onchange={onamount} />
  {/if}
  {#if hint}<span class="fp-muted hint">{m.imp_counterpart_hint()}</span>{/if}
  {#if offering}
    <RuleOffer {question} oncreate={oncreaterule} ondismiss={ondismissrule} />
  {/if}
{/if}
