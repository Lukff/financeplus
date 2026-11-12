<script lang="ts">
  import type { HTMLAttributes } from "svelte/elements";
  import { amountParts, type AmountSize } from "$lib/atoms";
  import type { AccountRef } from "$lib/register";

  interface Props extends Omit<HTMLAttributes<HTMLSpanElement>, "children"> {
    /** Centavos. Negative reads "−R$ …". */
    value: number;
    /** Pomar sizes: none (the surrounding text), "md" (13px), "lg" (30px) or "display" (32px). */
    size?: AmountSize;
    /** Muted ink (placeholder rows). */
    muted?: boolean;
    /** When set, `value` is a register amount in natural sign and is read for this account (liabilities flip, UX1-S1). */
    account?: { type: string };
    /** The account on the other side of the register line; picks the transfer style. */
    counterpart?: AccountRef;
  }

  let { value, size, muted = false, account, counterpart, class: className, ...rest }: Props = $props();

  const parts = $derived(amountParts({ value, size, muted, account, counterpart }));
</script>

<span class={[...parts.classes, className]} {...rest}>{parts.text}</span>
