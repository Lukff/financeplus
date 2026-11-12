<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import Amount from "./Amount.svelte";

  interface Props extends Omit<HTMLAttributes<HTMLElement>, "children"> {
    /** The muted label above the figure. */
    label: string;
    /** Centavos. Omit when `children` brings the figure (a change badge, for instance). */
    value?: number;
    /** `display` 32px (the one hero number), `lg` 30px, `kpi` 22px (the figures inside a card). */
    size?: "display" | "lg" | "kpi";
    /** Colour of the figure: `positive` is the income green, `negative` the loss red. */
    tone?: "positive" | "negative";
    /** `dl` renders a `<dt>`/`<dd>` pair, for a metric that sits inside a `<dl>`. */
    as?: "div" | "dl";
    /** `data-testid` of the label. */
    labelTestid?: string;
    /** `data-testid` of the figure itself. */
    valueTestid?: string;
    /** Extra content in the label line (a direction arrow). */
    labelExtra?: Snippet;
    /** Replaces the amount. */
    children?: Snippet;
    /** Small lines under the figure ("tenho · devo", a note). */
    caption?: Snippet;
  }

  let { label, value, size = "kpi", tone, as = "div", valueTestid, labelTestid, labelExtra, children, caption, class: className, ...rest }: Props = $props();

  const amountSize = $derived(size === "kpi" ? undefined : size);
</script>

{#snippet figure()}
  {#if children}
    {@render children()}
  {:else if value !== undefined}
    <Amount
      {value}
      size={amountSize}
      class={tone === "positive" ? "fp-amount--income" : undefined}
      style={tone === "negative" ? "color: var(--negative)" : undefined}
      data-testid={valueTestid}
    />
  {/if}
{/snippet}

<div class={["fp-metric", size === "display" ? "hero" : "compact", size === "kpi" && "kpi", className]} {...rest}>
  {#if as === "dl"}
    <dt class="fp-card-label" data-testid={labelTestid}>{label}{@render labelExtra?.()}</dt>
    <dd>{@render figure()}</dd>
  {:else}
    <span class="fp-card-label" data-testid={labelTestid}>{label}{@render labelExtra?.()}</span>
    {@render figure()}
  {/if}
  {@render caption?.()}
</div>

<style>
  /* The Pomar metric is 220px wide with an 8px gap: right for the hero number, too loose for the figures in a card. */
  .hero {
    gap: var(--space-3);
  }
  .compact {
    min-width: 0;
    gap: var(--space-1);
    align-items: flex-start;
  }
  dt {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  dd {
    margin: 0;
  }
  /* Pomar MetricCard: the figures inside a card are 18–24 px. */
  .kpi :global(.fp-amount) {
    font-size: 22px;
    line-height: 28px;
    letter-spacing: -0.01em;
  }
</style>
