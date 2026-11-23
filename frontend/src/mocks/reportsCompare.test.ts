import { describe, expect, it } from "vitest";
import { tagToneColor } from "../lib/charts/chartColors";
import type { MockAccount, MockSplit, MockTx } from "./accounts";
import { createReportBackend } from "./reports";
import type { MockTag } from "./tags";
import {
  canCompare,
  carryCompare,
  compareChart,
  isAncestor,
  pairRows,
  parseCompare,
  withCompare,
  type TagComparisonData,
} from "../lib/reportCompare";

const acc = (id: number, parentId: number, type: MockAccount["type"]): MockAccount => ({
  id,
  parentId,
  name: `a${id}`,
  type,
  subtype: "",
  placeholder: false,
  hidden: false,
  closed: false,
  raw: 0,
  entries: 0,
});
const tag = (id: number, parentId: number, name: string, hidden = false): MockTag => ({
  id,
  parentId,
  name,
  colorSlot: 0,
  hidden,
});

const accounts = [acc(1, 0, "asset"), acc(10, 1, "asset"), acc(2, 0, "expense"), acc(20, 2, "expense")];
// Casa(1) > Mercado(2); Lazer(3); Viagem(4); Secreta(5, hidden)
const tags = [
  tag(1, 0, "Casa"),
  tag(2, 1, "Mercado"),
  tag(3, 0, "Lazer"),
  tag(4, 0, "Viagem"),
  tag(5, 0, "Secreta", true),
];

let n = 0;
const split = (accountId: number, raw: number, tagIds: number[] = []): MockSplit => ({
  id: ++n,
  accountId,
  raw,
  tagIds,
  memo: "",
  reconcile: "none",
});
const tx = (date: string, splits: MockSplit[], over: Partial<MockTx> = {}): MockTx => ({
  id: ++n,
  date,
  time: "",
  description: "",
  notes: "",
  payeeId: 0,
  splits,
  ...over,
});

const posted: MockTx[] = [
  tx("2026-01-10", [split(20, 1000, [2]), split(10, -1000)]), // Mercado (inside Casa)
  tx("2026-01-12", [split(20, 400, [1]), split(10, -400)]), // Casa directly
  tx("2026-03-05", [split(20, 300, [3, 4]), split(10, -300)]), // Lazer + Viagem
  tx("2026-03-06", [split(20, 200, [3]), split(10, -200)]), // Lazer
  tx("2026-03-07", [split(20, -50, [3]), split(10, 50)]), // refund of Lazer
  tx("2026-03-08", [split(20, 999, [3]), split(10, -999)], { forecast: true }),
  tx("2026-03-09", [split(20, 70, [5]), split(10, -70)]), // hidden tag
];
const reports = createReportBackend({ accounts: () => accounts, posted: () => posted, tags: () => tags }).service;
const range = { from: "2026-01-01", to: "2026-03-31" };
const code = async (run: () => Promise<unknown>) => {
  try {
    await run();
    return "ok";
  } catch (e) {
    return (e as { cause: { code: string } }).cause.code;
  }
};

describe("mock ReportService.SpendingByTags", () => {
  it("builds zero-filled series, pairs and the distinct total", async () => {
    const c = (await reports.SpendingByTags(range, "expense", [3, 4, 1])) as unknown as TagComparisonData;
    expect(c.months).toEqual(["2026-01", "2026-02", "2026-03"]);
    expect(c.series.map((s) => [s.tagId, s.amounts, s.total])).toEqual([
      [3, [0, 0, 450], 450], // 300 + 200 - 50, forecast excluded
      [4, [0, 0, 300], 300],
      [1, [1400, 0, 0], 1400],
    ]);
    expect(c.pairs.find((p) => p.tagA === 3 && p.tagB === 4)).toMatchObject({ both: 300, bothCount: 1, nested: false });
    expect(c.pairs.find((p) => p.tagA === 3 && p.tagB === 1)).toMatchObject({ both: 0, bothCount: 0 });
    expect(c.total).toBe(450 + 1400); // the shared split once
    const sum = c.series.reduce((s, x) => s + x.total, 0);
    expect(c.total).toBeLessThanOrEqual(sum);
    expect(c.total).toBeGreaterThanOrEqual(Math.max(...c.series.map((s) => s.total)));
  });

  it("flags ancestor and descendant, and flags hidden tags", async () => {
    const c = (await reports.SpendingByTags(range, "expense", [1, 2, 5])) as unknown as TagComparisonData;
    expect(c.pairs.find((p) => p.tagA === 1 && p.tagB === 2)).toMatchObject({ both: 1000, nested: true });
    expect(c.series[2]).toMatchObject({ tagId: 5, hidden: true, total: 70 });
    expect(c.total).toBe(1400 + 70);
  });

  it("ignores the filter's own tags and validates", async () => {
    const c = (await reports.SpendingByTags(
      { ...range, tagIds: [5], includeUntagged: true },
      "expense",
      [3, 4],
    )) as unknown as TagComparisonData;
    expect(c.total).toBe(450);
    expect(await code(() => reports.SpendingByTags(range, "expense", [1]))).toBe("report_compare_tags_count");
    expect(await code(() => reports.SpendingByTags(range, "expense", [1, 1]))).toBe("report_compare_tags_count");
    expect(await code(() => reports.SpendingByTags(range, "expense", [1, 2, 3, 4, 5, 6, 7, 8, 9]))).toBe(
      "report_compare_tags_count",
    );
    expect(await code(() => reports.SpendingByTags(range, "expense", [1, 99]))).toBe("report_filter_unknown_tag");
    expect(await code(() => reports.SpendingByTags(range, "x", [1, 2]))).toBe("report_kind_unknown");
    expect(await code(() => reports.SpendingByTags(range, "expense", [1, 2]))).toBe("ok");
  });
});

describe("reportCompare helpers", () => {
  it("reads and writes the comparar key", () => {
    expect(parseCompare("/relatorios?aba=comparar&comparar=3,x,3,5,0")).toEqual([3, 5]);
    expect(parseCompare("/relatorios?comparar=1,2,3,4,5,6,7,8,9,10")).toHaveLength(8);
    expect(withCompare("/relatorios?aba=comparar", [2, 4])).toBe("/relatorios?aba=comparar&comparar=2%2C4");
    expect(withCompare("/relatorios?aba=comparar&comparar=2", [])).toBe("/relatorios?aba=comparar");
    expect(carryCompare("/relatorios?comparar=7,8", "/relatorios?aba=comparar&periodo=6-meses")).toBe(
      "/relatorios?aba=comparar&periodo=6-meses&comparar=7%2C8",
    );
  });

  it("checks the 2 to 8 range", () => {
    expect([0, 1, 2, 8, 9].map((n) => canCompare(Array.from({ length: n }, (_, i) => i + 1)))).toEqual([
      false,
      false,
      true,
      true,
      false,
    ]);
  });

  it("finds ancestors", () => {
    expect(isAncestor(tags, 1, 2)).toBe(true);
    expect(isAncestor(tags, 2, 1)).toBe(false);
    expect(isAncestor(tags, 3, 4)).toBe(false);
  });

  it("shapes the chart and the pair rows", async () => {
    const c = (await reports.SpendingByTags(range, "expense", [1, 2, 3, 4])) as unknown as TagComparisonData;
    const labels = { hidden: (name: string) => `${name} (oculta)` };
    const chart = compareChart(c, labels, (id) => ({ rootId: id <= 2 ? 1 : id, slot: id <= 2 ? 2 : id }));
    expect(chart.series.map((s) => s.key)).toEqual(["tag:1", "tag:2", "tag:3", "tag:4"]);
    expect(chart.series.map((s) => s.color)).toEqual([
      tagToneColor(2, 0, 2),
      tagToneColor(2, 1, 2),
      "var(--tag-3)",
      "var(--tag-4)",
    ]);
    expect(chart.categories[0].values["tag:1"]).toBe(1400);
    const rows = pairRows(c, labels, (a, b) => isAncestor(tags, a, b));
    expect(rows.map((r) => r.key)).toEqual(["1-2", "3-4"]); // biggest shared figure first; empty non-nested pairs left out
    expect(rows[0]).toMatchObject({ nested: true, container: "Casa", contained: "Mercado" });
  });
});
