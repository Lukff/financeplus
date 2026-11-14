<script lang="ts">
  // Back link above the title; at the right of the title, secondary actions then the primary action.
  import type { Snippet } from "svelte";
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import HelpTip from "./HelpTip.svelte";

  interface Props {
    title: string;
    /** Explanation of the page, behind a help icon next to the title. */
    help?: string | null;
    /** One line under the title (the register balance). */
    sub?: Snippet;
    secondary?: Snippet;
    /** `to` is the visible destination ("Contas"); `label` the accessible name ("Voltar para Contas"). */
    back?: { to: string; label: string; onclick: () => void };
    primary?: Snippet | null;
  }

  let { title, help, sub, secondary, back, primary }: Props = $props();
</script>

<header class="fp-page-head head">
  {#if back}
    <button type="button" class="back" aria-label={back.label} onclick={back.onclick}>
      <ArrowLeft class="fp-ico fp-ico--sm" aria-hidden="true" />{back.to}
    </button>
  {/if}
  <div class="title">
    <div class="line">
      <h1 class="text-title-2 fp-page-title name" title={title}>{title}</h1>
      {#if help}<HelpTip {title} text={help} />{/if}
    </div>
    {#if sub}<div class="sub">{@render sub()}</div>{/if}
  </div>
  {#if secondary || primary}
    <div class="actions">
      {@render secondary?.()}
      {@render primary?.()}
    </div>
  {/if}
</header>

<style>
  .head {
    align-items: flex-start;
  }
  .back {
    flex-basis: 100%;
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    width: max-content;
    margin-bottom: calc(-1 * var(--space-3));
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink-muted);
    font: inherit;
    cursor: pointer;
  }
  .back:hover,
  .back:focus-visible {
    color: var(--accent-ink);
    text-decoration: underline;
  }
  .title {
    flex: 1;
    min-width: 0;
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    min-width: 0;
  }
  .name {
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sub {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 var(--space-2);
  }
  .actions {
    display: flex;
    flex: 0 1 auto;
    flex-wrap: wrap;
    justify-content: flex-end;
    align-items: center;
    gap: var(--space-2);
    max-width: 100%;
  }
</style>
