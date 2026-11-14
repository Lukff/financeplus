<script lang="ts">
  import type { Snippet } from "svelte";
  import BackLink from "./BackLink.svelte";
  import HelpTip from "./HelpTip.svelte";

  interface Props {
    title: string;
    help?: string | null;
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
    <div class="back"><BackLink {...back} /></div>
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
    margin-bottom: calc(-1 * var(--space-3));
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
