import { errorMessage } from "./errors";

/**
 * Loads the data of one dashboard card on its own: its own loading state and its own error, so a
 * slow or failing card never holds the others back. Only the latest run counts, and data already
 * on screen stays while a reload is under way.
 */
export class CardLoader<T> {
  data = $state.raw<T | null>(null);
  loading = $state(true);
  error = $state("");
  #seq = 0;

  async run(load: () => Promise<T>): Promise<void> {
    const seq = ++this.#seq;
    try {
      const value = await load();
      if (seq !== this.#seq) return;
      this.data = value;
      this.error = "";
    } catch (e) {
      if (seq !== this.#seq) return;
      this.data = null;
      this.error = errorMessage(e);
    }
    this.loading = false;
  }
}
