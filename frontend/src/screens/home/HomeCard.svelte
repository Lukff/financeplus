<script lang="ts">
  import type { Snippet } from "svelte";
  import { m } from "$lib/paraglide/messages";
  import CardHeader from "$lib/components/CardHeader.svelte";

  interface Props {
    title: string;
    testid: string;
    loading?: boolean;
    error?: string;
    linkHref?: string;
    linkLabel?: string;
    children?: Snippet;
  }

  let { title, testid, loading = false, error = "", linkHref, linkLabel, children }: Props = $props();
  const titleId = $props.id();
</script>

<section class="fp-card" aria-labelledby={titleId} aria-busy={loading} data-testid={testid}>
  <CardHeader {title} {titleId} />
  {#if error}
    <p class="fp-hint fp-hint--error" role="alert">{m.home_dash_error({ error })}</p>
  {:else if loading}
    <p class="fp-muted">{m.home_dash_loading()}</p>
  {:else}
    <div class="fp-card-body">{@render children?.()}</div>
  {/if}
  {#if linkHref && linkLabel && !error}
    <div class="fp-card-foot"><a class="fp-btn fp-btn--soft" href={`#${linkHref}`}>{linkLabel}</a></div>
  {/if}
</section>

<style>
  p {
    margin: 0;
  }
</style>
