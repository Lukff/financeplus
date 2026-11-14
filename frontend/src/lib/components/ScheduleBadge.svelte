<script lang="ts">
  import CalendarSync from "@lucide/svelte/icons/calendar-sync";
  import Badge from "./Badge.svelte";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { schedulePath } from "$lib/scheduleLinks";

  // The schedule an entry belongs to; it opens that schedule's edit dialog in Planejar.
  interface Props {
    scheduleId: number;
    name: string;
    /** Runs before leaving for Planejar (a dialog that shows the badge closes itself here). */
    onnavigate?: () => void;
    /** Icon only, for table rows: the name is already the row's description, and stays in the tooltip. */
    compact?: boolean;
  }

  let { scheduleId, name, onnavigate, compact = false }: Props = $props();
</script>

<Badge
  tone="accent"
  data-testid="schedule-badge"
  title={name}
  aria-label={m.sched_badge_aria({ name })}
  onclick={(event) => {
    event.stopPropagation();
    onnavigate?.();
    router.go(schedulePath(scheduleId));
  }}
>
  <CalendarSync class="fp-ico fp-ico--sm" aria-hidden="true" />
  {#if !compact}<span class="name">{name}</span>{/if}
</Badge>

<style>
  .name {
    max-width: 20ch;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
