import { logFailure } from "./logFailure";
import { PayeeService, RegisterService } from "$bindings";
import type { AllEntry, PayeeItem } from "$bindings";
import { amountQuery, SEARCH_LIMIT } from "./search";
import { accountState } from "./accounts.svelte";
import { tagState } from "./tags.svelte";

/**
 * What the command bar's search mode reads besides the account and tag stores: the payees (loaded
 * when search opens) and the entries matching the typed text, asked from Go on each pause in typing.
 */
class BarSearch {
  payees = $state.raw<PayeeItem[]>([]);
  entries = $state.raw<AllEntry[]>([]);
  /** Every entry matching, not only the ones shown. */
  entryTotal = $state(0);
  /** The term `entries` answers; differs from the input while a query is on its way. */
  answered = $state("");
  #seq = 0;

  /** Loads the lists search mode matches against; called when the bar opens in search mode. */
  async prepare() {
    if (!tagState.loaded) tagState.refresh().catch(logFailure);
    if (!accountState.loaded) accountState.refresh().catch(logFailure);
    try {
      this.payees = (await PayeeService.List()) ?? [];
    } catch {
      this.payees = [];
    }
  }

  async query(term: string) {
    const seq = ++this.#seq;
    if (!term) {
      this.entries = [];
      this.entryTotal = 0;
      this.answered = "";
      return;
    }
    try {
      const page = await RegisterService.All({
        text: term,
        amount: amountQuery(term),
        dateFrom: "",
        dateTo: "",
        tagId: null,
        untagged: false,
        payeeId: null,
        accountId: null,
        limit: SEARCH_LIMIT,
        offset: 0,
      });
      if (seq !== this.#seq) return;
      this.entries = page.entries ?? [];
      this.entryTotal = page.total;
    } catch {
      if (seq !== this.#seq) return;
      this.entries = [];
      this.entryTotal = 0;
    }
    this.answered = term;
  }
}

export const barSearch = new BarSearch();
