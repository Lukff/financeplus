import type { Snippet } from "svelte";

// A tab inside a tabbed screen (Planejar, Organizar, Importar) puts its primary action and its help in the
// screen's page head, which the tab does not render itself.
class PageSlot {
  primary = $state.raw<Snippet | null>(null);
  help = $state<string | null>(null);
}

export const pageSlot = new PageSlot();

/** Call from a tab's script: the slot follows the tab while it is mounted. */
export function usePageSlot(get: () => { primary?: Snippet | null; help?: string | null }) {
  $effect(() => {
    const { primary = null, help = null } = get();
    pageSlot.primary = primary;
    pageSlot.help = help;
  });
  $effect(() => () => {
    pageSlot.primary = null;
    pageSlot.help = null;
  });
}
