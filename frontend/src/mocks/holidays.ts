// In-memory port of the holiday rules (internal/bookkeeping/holidays.go) for the mock bindings:
// the national holidays are computed, the user's are kept per ledger.

import { national } from "../lib/holidays";

interface UserHoliday {
  id: number;
  date: string;
  name: string;
  yearly: boolean;
}

interface State {
  carnival: boolean;
  list: UserHoliday[];
}

export function createHolidayBackend(
  ledgerId: () => string | null,
  fail: (code: string, params?: Record<string, unknown>) => never,
  ok: <T>(value: T) => Promise<T>,
  today: () => string,
) {
  const stores = new Map<string, State>();
  let seq = 1;

  function state(): State {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let s = stores.get(id);
    if (!s) stores.set(id, (s = { carnival: false, list: [] }));
    return s;
  }

  /** The business-day calendar of the ledger, for the mock scheduler (later stories). */
  function calendar() {
    const s = state();
    return { carnival: s.carnival, user: s.list.map((h) => ({ date: h.date, yearly: h.yearly })) };
  }

  const HolidayService = {
    Year: (year: number) => {
      const s = state();
      const y = year || Number(today().slice(0, 4));
      const items: { id: number; date: string; key: string; name: string; national: boolean; optional: boolean; yearly: boolean }[] = national(y).map((h) => ({
        id: 0, date: h.date, key: h.key, name: "", national: true, optional: h.optional, yearly: false,
      }));
      for (const h of s.list) {
        if (h.yearly) items.push({ id: h.id, date: `${y}${h.date.slice(4)}`, key: "", name: h.name, national: false, optional: false, yearly: true });
        else if (h.date.startsWith(String(y))) items.push({ id: h.id, date: h.date, key: "", name: h.name, national: false, optional: false, yearly: false });
      }
      items.sort((a, b) => a.date.localeCompare(b.date));
      return ok({ year: y, carnival: s.carnival, items });
    },

    Create: (input: { date: string; name: string; yearly: boolean }) => {
      const s = state();
      const name = input.name.trim().replace(/\s+/g, " ");
      if (!name || [...name].length > 80) fail("holiday_name_invalid", { max: 80 });
      if (!/^\d{4}-\d{2}-\d{2}$/.test(input.date) || Number.isNaN(Date.parse(input.date))) fail("holiday_date_invalid", { date: input.date });
      for (const h of s.list) {
        const sameDay = h.date === input.date;
        const sameMonthDay = h.date.slice(5) === input.date.slice(5);
        if ((!h.yearly && !input.yearly && sameDay) || (h.yearly && sameMonthDay) || (!h.yearly && input.yearly && sameDay)) {
          fail("holiday_duplicate", { date: input.date });
        }
      }
      const created = { id: seq++, date: input.date, name, yearly: input.yearly };
      s.list.push(created);
      return ok(created.id);
    },

    Delete: (id: number) => {
      const s = state();
      const at = s.list.findIndex((h) => h.id === id);
      if (at < 0) fail("holiday_not_found", { holiday_id: id });
      s.list.splice(at, 1);
      return ok(undefined);
    },

    SetCarnival: (on: boolean) => {
      state().carnival = on;
      return ok(undefined);
    },
  };

  return { HolidayService, calendar };
}
