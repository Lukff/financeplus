// Exchange rates of the mock ledger, like the core's: typed by hand plus the ones entries in another
// currency imply, and the conversions the totals use.

import type { MockAccount, MockTx } from "./model";

export interface MockRate {
  id: number;
  found: boolean;
  date: string;
  currency: string;
  num: number;
  den: number;
  source: string;
}

const gcd = (a: number, b: number): number => (b === 0 ? a : gcd(b, a % b));

const naturalSign = (type: string, raw: number) => (type === "asset" || type === "expense" ? raw : -raw);

interface RateDeps {
  ledgerId: () => string | null;
  mainCurrency: () => string;
  accounts: () => MockAccount[];
  posted: () => MockTx[];
  currencyOf: (a: MockAccount) => string;
  fail: (code: string, params?: Record<string, unknown>) => never;
  ok: <T>(value: T) => Promise<T>;
}

export function createRates(deps: RateDeps) {
  // Rates: typed by hand (kept here) plus the ones entries in another currency imply, like the core's
  // UNION of prices and cross-currency splits. Same-day ties: manual first, then newest id.
  const rateStores = new Map<string, MockRate[]>();
  let rateSeq = 1;
  function manualRates(): MockRate[] {
    const id = deps.ledgerId();
    if (!id) deps.fail("no_ledger_open");
    let list = rateStores.get(id);
    if (!list) rateStores.set(id, (list = []));
    return list;
  }
  function allRates(): MockRate[] {
    const list = deps.accounts();
    const main = deps.mainCurrency();
    const fromEntries: MockRate[] = [];
    for (const t of deps.posted())
      for (const sp of t.splits) {
        const account = list.find((a) => a.id === sp.accountId);
        if (!account || deps.currencyOf(account) === main || !sp.qty || !sp.raw) continue;
        const num = Math.abs(sp.raw);
        const den = Math.abs(sp.qty);
        const g = gcd(num, den);
        fromEntries.push({
          id: 1_000_000 + sp.id,
          found: true,
          date: t.date,
          currency: deps.currencyOf(account),
          num: num / g,
          den: den / g,
          source: "entry",
        });
      }
    return [...manualRates(), ...fromEntries].sort(
      (a, b) =>
        b.date.localeCompare(a.date) || Number(b.source === "manual") - Number(a.source === "manual") || b.id - a.id,
    );
  }
  function latestRate(currency: string, date: string): MockRate | undefined {
    return allRates().find((r) => r.currency === currency && r.date <= date);
  }
  /** Half away from zero, like the core's Convert. */
  const convert = (q: number, r: MockRate) => Math.sign(q) * Math.round((Math.abs(q) * r.num) / r.den);
  /** The account's balance in the main currency at the newest rate; null when it is in the main one or has no rate. */
  function mainBalanceOf(a: MockAccount): number | null {
    const cur = deps.currencyOf(a);
    if (cur === deps.mainCurrency()) return null;
    const r = latestRate(cur, "9999-12-31");
    return r ? naturalSign(a.type, convert(a.raw, r)) : null;
  }
  /** The account's raw balance counted in the main currency (0 when no rate converts it yet). */
  function mainRaw(a: MockAccount): number {
    const cur = deps.currencyOf(a);
    if (cur === deps.mainCurrency()) return a.raw;
    const r = latestRate(cur, "9999-12-31");
    return r ? convert(a.raw, r) : 0;
  }
  const RateService = {
    Latest: (currency: string, date: string) =>
      deps.ok(
        latestRate(currency, date) ?? { id: 0, found: false, date: "", currency: "", num: 0, den: 0, source: "" },
      ),
    List: () => deps.ok(allRates()),
    Create: (date: string, currency: string, rate: string) => {
      const m = /^\s*(\d+)(?:[.,](\d+))?\s*$/.exec(rate);
      if (!m || Number(`${m[1]}${m[2] ?? ""}`) === 0) deps.fail("invalid_rate");
      if (currency === deps.mainCurrency()) deps.fail("rate_same_currency");
      // Both currencies have 2 decimals here, so the major-unit rate is the minor-unit ratio too.
      const num = Number(`${m![1]}${m![2] ?? ""}`);
      const den = 10 ** (m![2]?.length ?? 0);
      const g = gcd(num, den);
      const item = { id: rateSeq++, found: true, date, currency, num: num / g, den: den / g, source: "manual" };
      manualRates().push(item);
      return deps.ok(item.id);
    },
    Delete: (id: number) => {
      const list = manualRates();
      const idx = list.findIndex((r) => r.id === id);
      if (idx < 0) deps.fail("rate_not_found", { rate_id: id });
      list.splice(idx, 1);
      return deps.ok(undefined);
    },
  };
  return { latestRate, mainBalanceOf, mainRaw, RateService };
}
