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
    <div class="body">{@render children?.()}</div>
  {/if}
  {#if linkHref && linkLabel && !error}
    <div class="foot"><a class="fp-btn fp-btn--soft" href={`#${linkHref}`}>{linkLabel}</a></div>
  {/if}
</section>

<style>
  /* One height for every dashboard card, so the grid lines up; what does not fit scrolls inside the
     card, and the link stays at the bottom. */
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-width: 0;
    height: var(--home-card-height, 420px);
    box-sizing: border-box;
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    /* Room for focus rings and the scrollbar. */
    margin: -2px;
    padding: 2px;
  }
  .foot {
    margin-top: auto;
    flex: none;
  }
  .foot a {
    text-decoration: none;
  }
  p {
    margin: 0;
  }
</style>
