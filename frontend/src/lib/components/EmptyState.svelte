<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";
  import Button from "./Button.svelte";

  interface EmptyAction {
    label: string;
    variant?: "primary" | "secondary" | "ghost";
    shortcut?: string;
    onclick: () => void;
  }

  interface Props {
    icon: LucideIcon;
    title: string;
    text?: string;
    /** `invite` for "nothing here yet", `neutral` for "nothing found". */
    tone?: "invite" | "neutral";
    /** At most two; the main one is a primary Button. */
    actions?: EmptyAction[];
    /** One line inside a section ("nothing in the next 30 days"), instead of a centered block. */
    compact?: boolean;
  }

  let { icon: Icon, title, text, tone = "invite", actions = [], compact = false }: Props = $props();
</script>

{#if compact}
  <div class="fp-empty fp-empty--compact">
    <span class={["fp-empty-ico", tone === "neutral" && "neutral"]}><Icon class="fp-ico" aria-hidden="true" /></span>
    <p>
      <strong>{title}</strong>{#if text}<br /><span class="fp-muted">{text}</span>{/if}
    </p>
  </div>
{:else}
  <div class="fp-empty">
    <span class={["fp-empty-ico", tone === "neutral" && "neutral"]}
      ><Icon class="fp-ico fp-ico--lg" aria-hidden="true" /></span
    >
    <h3>{title}</h3>
    {#if text}<p>{text}</p>{/if}
    {#if actions.length}
      <div class="fp-row actions">
        {#each actions as action (action.label)}
          <Button variant={action.variant ?? "secondary"} shortcut={action.shortcut} onclick={action.onclick}>
            {action.label}
          </Button>
        {/each}
      </div>
    {/if}
  </div>
{/if}

<style>
  .neutral {
    background: var(--surface-sunken);
    color: var(--ink-muted);
  }
  .actions {
    justify-content: center;
    margin-top: 6px;
  }
</style>
