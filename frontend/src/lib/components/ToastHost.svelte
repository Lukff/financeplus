<script lang="ts">
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Info from "@lucide/svelte/icons/info";
  import X from "@lucide/svelte/icons/x";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";

  const icons = { success: CircleCheck, error: TriangleAlert, neutral: Info };
</script>

<div class="host">
  {#each toasts.items as toast (toast.id)}
    {@const Icon = icons[toast.tone]}
    <div
      class={["fp-toast", toast.tone !== "neutral" && `fp-toast--${toast.tone}`]}
      role={toast.tone === "error" ? "alert" : "status"}
    >
      <span class="fp-toast-ico"><Icon class="fp-ico fp-ico--lg" aria-hidden="true" /></span>
      <span class="fp-toast-text">
        {toast.title}
        {#if toast.detail}<small>{toast.detail}</small>{/if}
      </span>
      {#if toast.action}
        {@const action = toast.action}
        <button
          type="button"
          onclick={() => {
            action.run();
            toasts.dismiss(toast.id);
          }}>{action.label}</button
        >
      {/if}
      <button type="button" class="close" aria-label={m.toast_dismiss()} onclick={() => toasts.dismiss(toast.id)}>
        <X class="fp-ico" aria-hidden="true" />
      </button>
    </div>
  {/each}
</div>

<style>
  .host {
    position: fixed;
    right: var(--space-6);
    bottom: var(--space-6);
    z-index: var(--z-toast);
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    align-items: flex-end;
    pointer-events: none;
  }
  /*
   * A toast is a passive notice floating over the page: only its own buttons take the pointer.
   * Its body lets clicks through, so a toast that is still on screen never swallows a click meant
   * for a control underneath it (the stack covers the bottom right corner for up to 6 s each).
   */
  .host > :global(.fp-toast) {
    animation: enter var(--duration-base) var(--easing-standard);
  }
  .host > :global(.fp-toast button) {
    pointer-events: auto;
  }
  .close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    padding: 0;
  }
  @keyframes enter {
    from {
      opacity: 0;
      transform: translateY(8px);
    }
  }
</style>
