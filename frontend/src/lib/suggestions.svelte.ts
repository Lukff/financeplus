import { ScheduleService } from "$bindings";
import { m } from "$lib/paraglide/messages";
import { router } from "$lib/router.svelte";
import { toasts } from "$lib/toasts.svelte";

/** The path of the suggestions tab of the Agendados screen. */
export const SUGGESTIONS_PATH = "/agendados?aba=sugestoes";

/** How many suggestions of recurring charges there were the last time they were looked for. */
class SuggestionState {
  count = $state(0);

  /** Remembers the count the Agendados screen found. */
  set(n: number) {
    this.count = n;
  }

  /** After an import: looks again and tells the user when something new turned up. */
  async notifyIfNew() {
    const before = this.count;
    try {
      const found = (await ScheduleService.Suggestions()) ?? [];
      this.count = found.length;
      if (found.length > before) {
        toasts.push({
          title: m.sugg_import_found({ count: String(found.length) }),
          tone: "neutral",
          action: { label: m.sugg_import_see(), run: () => router.go(SUGGESTIONS_PATH) },
        });
      }
    } catch {
      // The hint is an extra: a failure here never gets in the way of the import.
    }
  }
}

export const suggestionState = new SuggestionState();
