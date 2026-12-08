<script lang="ts">
  import WandSparkles from "@lucide/svelte/icons/wand-sparkles";
  import { m } from "$lib/paraglide/messages";
  import Button from "$lib/components/Button.svelte";

  interface Props {
    /** What the rule would always do, as a question. */
    question: string;
    oncreate: () => void;
    ondismiss: () => void;
  }

  let { question, oncreate, ondismiss }: Props = $props();
</script>

<span class="offer" role="group" aria-label={m.imp_rule_offer_label()} data-testid="rule-offer">
  <WandSparkles class="fp-ico" aria-hidden="true" />
  <span>{question}</span>
  <span class="offeractions">
    <Button variant="secondary" size="sm" onclick={oncreate}>{m.imp_rule_offer_create()}</Button>
    <Button variant="quiet" size="sm" onclick={ondismiss}>{m.imp_rule_offer_dismiss()}</Button>
  </span>
</span>

<style>
  .offer {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
    margin: 2px 0 var(--space-1);
    padding: var(--space-1) var(--space-2);
    border-radius: var(--radius-md);
    background: var(--accent-soft);
    color: var(--accent-ink);
    font-size: 0.8125rem;
    font-weight: 600;
    line-height: 1.125rem;
    max-width: 100%;
  }
  .offeractions {
    display: flex;
    gap: var(--space-1);
  }
</style>
