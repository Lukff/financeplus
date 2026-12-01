import { formatCount } from "./format";
import type { LineAction, ReviewSummary } from "./importing";
import { m } from "./paraglide/messages";

/** Records a possible duplicate as the entry it repeats, or leaves it out again. */
export function toggleMatch(actions: Record<number, LineAction>, index: number): Record<number, LineAction> {
  return { ...actions, [index]: actions[index] === "match" ? "skip" : "match" };
}

/** The lines of the review summary that follow the counts: what the commit will do besides plain entries. */
export function summaryNotes(
  s: ReviewSummary,
  extra: { forecasts: number; plans: number; discounts: number },
): { id: string; text: string }[] {
  const note = (id: string, n: number, one: () => string, many: (p: { count: string }) => string) =>
    n > 0 ? [{ id, text: n === 1 ? one() : many({ count: formatCount(n) }) }] : [];
  return [
    ...note("transfer", s.transfer, m.imp_sum_transfer_one, m.imp_sum_transfer),
    ...note("forecast", extra.forecasts, m.imp_sum_forecast_one, m.imp_sum_forecast),
    ...note("plans", extra.plans, m.imp_sum_plans_one, m.imp_sum_plans),
    ...note("discounts", extra.discounts, m.imp_sum_discount_one, m.imp_sum_discounts),
    ...note("linked", s.link, m.imp_sum_linked_one, m.imp_sum_linked),
    ...note("matched", s.match, m.imp_sum_matched_one, m.imp_sum_matched),
  ];
}

/** What the notice after an import says: the new entries, and apart the lines that became transfers. */
export function importedNotice(result: { created: number; linked: number; matched: number }): {
  title: string;
  detail?: string;
} {
  const { created, linked, matched } = result;
  const title =
    created === 1
      ? m.imp_done_one()
      : created === 0 && linked + matched > 0
        ? m.imp_done_none()
        : m.imp_done({ count: formatCount(created) });
  const details = [
    linked > 0 && (linked === 1 ? m.imp_done_detail_one() : m.imp_done_detail({ linked: formatCount(linked) })),
    matched > 0 && (matched === 1 ? m.imp_done_matched_one() : m.imp_done_matched({ matched: formatCount(matched) })),
  ].filter(Boolean);
  return details.length === 0 ? { title } : { title, detail: details.join(" ") };
}
