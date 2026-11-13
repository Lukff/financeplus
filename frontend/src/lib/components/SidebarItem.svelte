<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";

  interface Props {
    href: string;
    icon: LucideIcon;
    label: string;
    /** Pending count (full form: badge; rail form: dot). */
    count?: number;
    current?: boolean;
    /** Collapsed form: icon only, with the label as `aria-label` and `title`. */
    rail?: boolean;
  }

  let { href, icon: Icon, label, count, current = false, rail = false }: Props = $props();
</script>

{#if rail}
  <a
    {href}
    class="fp-navitem fp-navitem--rail"
    aria-current={current ? "page" : undefined}
    aria-label={count ? `${label} (${count})` : label}
    title={label}
  >
    <Icon class="fp-ico fp-ico--lg" aria-hidden="true" />
    {#if count}<span class="fp-dot" aria-hidden="true"></span>{/if}
  </a>
{:else}
  <a {href} class="fp-navitem" aria-current={current ? "page" : undefined}>
    <Icon class="fp-ico fp-ico--lg" aria-hidden="true" />
    {label}
    {#if count}<span class="fp-count" aria-label={String(count)}>{count}</span>{/if}
  </a>
{/if}

<style>
  /* The count is a soft tone in the sidebar: a quiet reminder, not a call for attention. */
  .fp-count {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }
</style>
