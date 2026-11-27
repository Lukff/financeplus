<script lang="ts">
  import type { HTMLAttributes } from "svelte/elements";
  import { amountParts, type AmountSize } from "$lib/atoms";
  import type { AccountRef } from "$lib/register";

  interface Props extends Omit<HTMLAttributes<HTMLSpanElement>, "children"> {
    /** Minor units. Negative reads "−<symbol> …". Optional only when `text` is given. */
    value?: number;
    /** ISO 4217 code (defaults to the open ledger's currency). */
    currency?: string;
    /** Verbatim text in place of the formatted value ("~ R$ 10,00", "a definir"): the amount classes still apply. */
    text?: string;
    /** Pomar sizes: none (the surrounding text), "md" (13px), "lg" (30px) or "display" (32px). */
    size?: AmountSize;
    /** Muted ink (placeholder rows). */
    muted?: boolean;
    /** Fixed tone when `account` is not given: "income" (green), "transfer" (muted) or "forecast" (an estimate, blue). */
    tone?: "income" | "transfer" | "forecast";
    /** When set, `value` is a register amount in natural sign and is read for this account (liabilities flip). */
    account?: { type: string };
    /** The account on the other side of the register line; picks the transfer style. */
    counterpart?: AccountRef;
  }

  let {
    value = 0,
    currency,
    text,
    size,
    muted = false,
    tone,
    account,
    counterpart,
    class: className,
    ...rest
  }: Props = $props();

  const parts = $derived(amountParts({ value, currency, size, muted, tone, account, counterpart }));
</script>

<span class={[...parts.classes, className]} {...rest}>{text ?? parts.text}</span>
