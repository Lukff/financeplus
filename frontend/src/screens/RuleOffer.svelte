<script lang="ts">
  import WandSparkles from "@lucide/svelte/icons/wand-sparkles";
  import { m } from "$lib/paraglide/messages";
  import Button from "$lib/components/Button.svelte";

  interface Props {
    /** The tags the user just chose, as text. */
    tag: string;
    /** What a new rule would match: the cleaned name of the description. */
    text: string;
    /** "Criar regra": opens the rule editor prefilled from the line. */
    oncreate: () => void;
    /** "Agora não": the same description is not offered again for now. */
    ondismiss: () => void;
  }

  let { tag, text, oncreate, ondismiss }: Props = $props();
</script>

<!-- The rule-from-correction prompt (M2-S8), shared by the import review and the to-review list. -->
<span class="offer" role="group" aria-label={m.imp_rule_offer_label()} data-testid="rule-offer">
  <WandSparkles class="fp-ico" aria-hidden="true" />
  <span>{m.imp_rule_offer({ tag, text })}</span>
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
    font-size: 13px;
    font-weight: 600;
    line-height: 18px;
    max-width: 100%;
  }
  .offeractions {
    display: flex;
    gap: var(--space-1);
  }
</style>
