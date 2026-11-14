<script lang="ts">
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";

  interface Props {
    /** Visible destination ("Contas"). */
    to: string;
    /** Accessible name ("Voltar para Contas"). */
    label: string;
    onclick: () => void;
    class?: string;
  }

  let { to, label, onclick, class: className }: Props = $props();
</script>

<button type="button" class={["back", className]} aria-label={label} {onclick}>
  <ArrowLeft class="fp-ico fp-ico--sm" aria-hidden="true" />{to}
</button>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    width: max-content;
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
</style>
