<script lang="ts">
  import Badge from "$lib/components/Badge.svelte";
  import MoneyInput from "$lib/components/MoneyInput.svelte";
  import { formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    kind: "main" | "counterpart";
    currency: string;
    value: number | null;
    onchange: (value: number | null) => void;
    rateDate?: string;
    defaultMainAmount?: number | null;
  }

  let { kind, currency, value, onchange, rateDate = "", defaultMainAmount = null }: Props = $props();

  const missing = $derived((value ?? 0) <= 0);
  const prefilled = $derived(defaultMainAmount === null ? null : Math.abs(defaultMainAmount));
</script>

<span
  class={kind === "main" ? "payee" : "counterpart"}
  data-testid={kind === "main" ? "main-amount" : "counterpart-amount"}
>
  <span class={kind === "main" ? "payeefield" : "cpfield"}>
    <MoneyInput
      label={kind === "main" ? m.imp_main_amount_label({ currency }) : m.imp_counterpart_amount_label({ currency })}
      {currency}
      bind:value={() => value, onchange}
    />
  </span>
  {#if missing}
    <Badge tone="warning">{kind === "main" ? m.imp_main_amount_missing() : m.imp_counterpart_amount_missing()}</Badge>
  {:else if kind === "main" && rateDate && value === prefilled}
    <span class="fp-muted hint">{m.imp_main_amount_rate({ date: formatDate(rateDate) })}</span>
  {/if}
</span>
