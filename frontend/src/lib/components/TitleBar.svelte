<script lang="ts">
  import Search from "@lucide/svelte/icons/search";
  import { m } from "$lib/paraglide/messages";

  interface Props {
    /** Shortcut shown next to the command, e.g. "Ctrl K"; hidden when empty. */
    commandShortcut?: string;
    /** Without it the command is not shown (no ledger open). */
    oncommand?: () => void;
    /** Off where the OS draws its own window buttons (macOS). */
    controls?: boolean;
    maximized?: boolean;
    onminimize?: () => void;
    onmaximize?: () => void;
    onclose?: () => void;
  }

  let {
    commandShortcut,
    oncommand,
    controls = true,
    maximized = false,
    onminimize,
    onmaximize,
    onclose,
  }: Props = $props();

  const maxLabel = $derived(maximized ? m.titlebar_restore() : m.titlebar_maximize());
</script>

<header class="fp-titlebar" aria-label={m.titlebar_label()}>
  <div class="fp-titlebar-brand">
    <span class="fp-titlebar-mark" aria-hidden="true">
      <svg viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
        <path d="M5 1.5v7M1.5 5h7" />
      </svg>
    </span>
    <span class="fp-titlebar-name">Finance<b>Plus</b></span>
  </div>
  {#if oncommand}
    <button type="button" class="fp-titlebar-cmd" onclick={oncommand}>
      <Search class="fp-ico" aria-hidden="true" />
      <span>{m.titlebar_command()}</span>
      {#if commandShortcut}<kbd class="fp-kbd">{commandShortcut}</kbd>{/if}
    </button>
  {:else}
    <div class="fp-titlebar-drag"></div>
  {/if}
  <div class="fp-titlebar-end">
    <div class="fp-titlebar-drag"></div>
    {#if controls}
      <div class="fp-titlebar-ctl">
        <button type="button" class="fp-titlebar-min" aria-label={m.titlebar_minimize()} onclick={onminimize}>
          <svg viewBox="0 0 10 10" aria-hidden="true"><path d="M0 5.5h10" stroke="currentColor" /></svg>
        </button>
        <button type="button" class="fp-titlebar-max" aria-label={maxLabel} onclick={onmaximize}>
          {#if maximized}
            <svg viewBox="0 0 10 10" fill="none" stroke="currentColor" aria-hidden="true">
              <rect x="0.5" y="2.5" width="7" height="7" rx="1" /><path
                d="M2.5 2.5V1.5a1 1 0 0 1 1-1h5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1h-1"
              />
            </svg>
          {:else}
            <svg viewBox="0 0 10 10" fill="none" stroke="currentColor" aria-hidden="true">
              <rect x="0.5" y="0.5" width="9" height="9" rx="1" />
            </svg>
          {/if}
        </button>
        <button type="button" class="fp-titlebar-close" aria-label={m.titlebar_close()} onclick={onclose}>
          <svg viewBox="0 0 10 10" stroke="currentColor" aria-hidden="true"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" /></svg>
        </button>
      </div>
    {/if}
  </div>
</header>
