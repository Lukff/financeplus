<script lang="ts">
  // The shell of a dashboard card on the Home: title, its own loading and error states, content
  // and a link to the full screen. Each card brings its data; this only frames it.
  import type { Snippet } from "svelte";
  import { m } from "$lib/paraglide/messages";
  import CardHeader from "$lib/components/CardHeader.svelte";

  interface Props {
    title: string;
    testid: string;
    loading?: boolean;
    /** The message of a failed load: shown in place of the content, without touching other cards. */
    error?: string;
    linkHref?: string;
    linkLabel?: string;
    children?: Snippet;
  }

  let { title, testid, loading = false, error = "", linkHref, linkLabel, children }: Props = $props();
  const titleId = $props.id();
</script>

<section class="fp-card card" aria-labelledby={titleId} aria-busy={loading} data-testid={testid}>
  <CardHeader {title} {titleId} />
  {#if error}
    <p class="fp-hint fp-hint--error" role="alert">{m.home_dash_error({ error })}</p>
  {:else if loading}
    <p class="fp-muted">{m.home_dash_loading()}</p>
  {:else}
    {@render children?.()}
  {/if}
  {#if linkHref && linkLabel && !error}
    <div class="foot"><a class="fp-btn fp-btn--soft" href={`#${linkHref}`}>{linkLabel}</a></div>
  {/if}
</section>

<style>
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-width: 0;
  }
  .foot {
    margin-top: auto;
  }
  .foot a {
    text-decoration: none;
  }
  p {
    margin: 0;
  }
</style>
