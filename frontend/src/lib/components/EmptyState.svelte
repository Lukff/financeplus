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
  }

  let { icon: Icon, title, text, tone = "invite", actions = [] }: Props = $props();
</script>

<div class="fp-empty">
  <span class={["fp-empty-ico", tone === "neutral" && "neutral"]}><Icon class="fp-ico fp-ico--lg" aria-hidden="true" /></span>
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
