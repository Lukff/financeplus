import { ReportFilterService } from "$bindings";
import type { ReportTab } from "./reportFilter";
import type { SavedReportSet } from "./reportSets";

/**
 * The saved filter sets of the report tab on screen, mirrored from Go after each change, and which
 * set was applied last (the bar shows it as active while the filters still match it).
 */
class ReportSetState {
  tab = $state<ReportTab | null>(null);
  sets = $state.raw<SavedReportSet[]>([]);
  /** The set applied last on this tab; null after a tab change. */
  appliedId = $state<number | null>(null);

  /** Loads the sets of a tab; an answer for a tab that is no longer the one on screen is dropped. */
  async load(tab: ReportTab): Promise<SavedReportSet[]> {
    if (this.tab !== tab) {
      this.tab = tab;
      this.sets = [];
      this.appliedId = null;
    }
    const list = ((await ReportFilterService.List(tab)) ?? []) as SavedReportSet[];
    if (this.tab === tab) this.sets = list;
    return list;
  }

  /** Reloads the current tab after a change. */
  async refresh() {
    if (this.tab) await this.load(this.tab);
  }

  /** Forgets everything: called when the open ledger changes. */
  reset() {
    this.tab = null;
    this.sets = [];
    this.appliedId = null;
  }
}

export const reportSetState = new ReportSetState();
