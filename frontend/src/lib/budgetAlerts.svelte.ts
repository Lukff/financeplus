import { BudgetService } from "$bindings";

/**
 * How many budgets of the current month are over their ceiling (the badge of the "Orçamentos"
 * sidebar item, and later the Home line). Mirrored from Go, read only: refreshed on open, on route
 * change, on window focus and after every write that refreshes the accounts.
 */
class BudgetAlertState {
  over = $state(0);
  #seq = 0;

  /** Forgets the count: called when the open ledger changes. */
  reset() {
    this.#seq++;
    this.over = 0;
  }

  async refresh() {
    const seq = ++this.#seq;
    let next = 0;
    try {
      next = (await BudgetService.OverCount()) ?? 0;
    } catch {
      next = 0; // no ledger open or a closing race: no badge
    }
    if (seq === this.#seq) this.over = next;
  }
}

export const budgetAlerts = new BudgetAlertState();
