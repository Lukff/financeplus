// Layout is kept per ledger and mirrored in sessionStorage to survive page reloads.

import { addMonths } from "../lib/cards";
import { MAX_LAYOUT_IDS, cleanLayout, defaultLayout, type UpcomingRow } from "../lib/homeDashboard";

interface DueRow {
  transactionId: number;
  scheduleId: number;
  date: string;
  description: string;
  payee: string;
  kind: string;
  amount: number;
  currency?: string;
  unknown: boolean;
  estimated: boolean;
}

interface CardAccount {
  id: number;
  name: string;
  subtype: string;
  type: string;
  placeholder: boolean;
  closingDay?: number;
  dueDay?: number;
}

interface StatementFigures {
  month: string;
  due: string;
  state: string;
  remaining: number;
  forecast: number;
}

export interface HomeDashboardDeps {
  ledgerId: () => string | null;
  accounts: () => CardAccount[];
  today: () => string;
  /** Schedule forecasts up to `days` ahead, overdue included. */
  due: (days: number) => Promise<DueRow[]>;
  statement: (cardId: number, month: string, today: string) => StatementFigures;
}

const WINDOW_DAYS = 90;
const MAX_UPCOMING = 20;
const STORAGE_KEY = "mock-home-layout";
const HIDDEN_KEY = "mock-home-hidden-trees";
const MAX_HIDDEN_TREES = 256;

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

function addDaysIso(date: string, n: number): string {
  const [y, m, d] = date.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d + n)).toISOString().slice(0, 10);
}

/** Tests make a card fail on purpose: `window.__mockHomeFail = ["Upcoming"]` (method names). */
function maybeFail(method: string) {
  const list = (globalThis as { __mockHomeFail?: string[] }).__mockHomeFail;
  if (list?.includes(method)) fail("internal_error");
}

export function createHomeDashboardBackend(deps: HomeDashboardDeps) {
  const layouts = new Map<string, string[]>();

  function read(id: string): string[] {
    const known = layouts.get(id);
    if (known) return known;
    try {
      const raw = sessionStorage.getItem(`${STORAGE_KEY}:${id}`);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed)) return cleanLayout(parsed);
      }
    } catch {
      /* no storage: the default layout */
    }
    return defaultLayout();
  }

  const hiddenTrees = new Map<string, number[]>();

  function readHidden(id: string): number[] {
    const known = hiddenTrees.get(id);
    if (known) return known;
    try {
      const raw = sessionStorage.getItem(`${HIDDEN_KEY}:${id}`);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed)) return cleanHidden(parsed);
      }
    } catch {
      /* no storage: nothing hidden */
    }
    return [];
  }

  const cleanHidden = (ids: readonly unknown[]): number[] =>
    [...new Set(ids.filter((v): v is number => Number.isInteger(v) && (v as number) > 0))].sort((a, b) => a - b);

  const ledger = () => deps.ledgerId() ?? fail("no_ledger_open");

  return {
    Layout: () => Promise.resolve([...read(ledger())]),

    SetLayout: (ids: string[] | null) => {
      const id = ledger();
      const input = ids ?? [];
      if (input.length > MAX_LAYOUT_IDS) fail("home_layout_invalid", { max: MAX_LAYOUT_IDS });
      const next = cleanLayout(input);
      // Unchanged means no write.
      if (next.length !== read(id).length || next.some((c, i) => c !== read(id)[i])) {
        layouts.set(id, next);
        try {
          sessionStorage.setItem(`${STORAGE_KEY}:${id}`, JSON.stringify(next));
        } catch {
          /* ignore */
        }
      }
      return Promise.resolve([...next]);
    },

    HiddenTrees: () => Promise.resolve([...readHidden(ledger())]),

    SetHiddenTrees: (ids: number[] | null) => {
      const id = ledger();
      const input = ids ?? [];
      if (input.length > MAX_HIDDEN_TREES) fail("home_hidden_trees_invalid", { max: MAX_HIDDEN_TREES });
      const next = cleanHidden(input);
      hiddenTrees.set(id, next);
      try {
        sessionStorage.setItem(`${HIDDEN_KEY}:${id}`, JSON.stringify(next));
      } catch {
        /* ignore */
      }
      return Promise.resolve([...next]);
    },

    Upcoming: async (limit: number): Promise<UpcomingRow[]> => {
      maybeFail("Upcoming");
      ledger();
      const today = deps.today();
      const until = addDaysIso(today, WINDOW_DAYS);
      const cap = Math.min(limit > 0 ? limit : 5, MAX_UPCOMING);
      const out: UpcomingRow[] = [];

      for (const f of await deps.due(WINDOW_DAYS)) {
        if (f.unknown || f.date < today || f.date > until) continue;
        out.push({
          kind: "forecast",
          date: f.date,
          description: f.payee || f.description,
          amount: f.amount,
          currency: f.currency ?? "",
          estimated: f.estimated,
          flow: f.kind,
          transactionId: f.transactionId,
          scheduleId: f.scheduleId,
          accountId: 0,
          month: "",
        });
      }
      for (const card of deps.accounts()) {
        if (
          card.type !== "liability" ||
          card.subtype !== "credit_card" ||
          card.placeholder ||
          !card.closingDay ||
          !card.dueDay
        )
          continue;
        const from = addMonths(today.slice(0, 7), -1);
        const to = addMonths(until.slice(0, 7), 1);
        for (let month = from; month <= to; month = addMonths(month, 1)) {
          const st = deps.statement(card.id, month, today);
          const amount = st.remaining + st.forecast;
          if (st.due < today || st.due > until || amount <= 0) continue;
          out.push({
            kind: "statement",
            date: st.due,
            description: card.name,
            amount,
            currency: "",
            estimated: st.state === "open" || st.forecast > 0,
            flow: "",
            transactionId: 0,
            scheduleId: 0,
            accountId: card.id,
            month,
          });
        }
      }
      out.sort(
        (a, b) =>
          a.date.localeCompare(b.date) ||
          a.kind.localeCompare(b.kind) ||
          a.transactionId + a.accountId - (b.transactionId + b.accountId),
      );
      return out.slice(0, cap);
    },
  };
}
