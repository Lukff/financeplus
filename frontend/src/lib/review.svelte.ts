import { ReviewService } from "$bindings";
import { queryFor, emptyFilters } from "./review";

/**
 * How many transactions are waiting in the "A revisar" list. One source for every place that shows
 * it (the "A revisar" tab, the badge of Contas, the strip on Início); the per-account counts come
 * from the same list, filtered by account.
 */
class ReviewState {
  count = $state(0);
  /** Waiting transactions per account id (only accounts with a queue are present). */
  byAccount = $state.raw<Record<number, number>>({});

  async refresh() {
    this.count = await ReviewService.Count();
  }

  /** Counts the queue of each given account; the total is refreshed with it so the two agree. */
  async refreshAccounts(ids: readonly number[]) {
    const [total, totals] = await Promise.all([
      ReviewService.Count(),
      Promise.all(
        ids.map(
          async (id) =>
            [id, (await ReviewService.List(queryFor({ ...emptyFilters, accountId: id }, 1, 0))).total] as const,
        ),
      ),
    ]);
    this.count = total;
    this.byAccount = Object.fromEntries(totals.filter(([, n]) => n > 0));
  }
}

export const reviewState = new ReviewState();
