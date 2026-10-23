import { ReviewService } from "$bindings";

/** How many transactions are waiting in the "A revisar" list, shown on its tab. */
class ReviewState {
  count = $state(0);

  async refresh() {
    this.count = await ReviewService.Count();
  }
}

export const reviewState = new ReviewState();
