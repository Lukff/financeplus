import { describe, expect, it } from "vitest";
import { NEUTRAL_COLOR, tagToneColor } from "./charts/chartColors";
import {
  barItems,
  barsSum,
  breadcrumb,
  carrySpendingState,
  chartRange,
  effectiveNode,
  flattenTags,
  monthSpan,
  parseSpendingState,
  stackedData,
  tagIdOfKey,
  treesShown,
  withSpendingState,
  type FlatTag,
  type Labels,
  type TagBreakdownData,
  type TagMonthlyData,
  type TagRowData,
  type TagSeriesData,
  type TreeInfo,
} from "./reportSpending";

const tag = (id: number, parentId: number, name: string, hidden = false): FlatTag => ({ id, parentId, name, hidden });
const tags = [tag(1, 0, "Casa"), tag(2, 1, "Mercado"), tag(3, 2, "Feira"), tag(4, 0, "Lazer")];

const labels: Labels = {
  direct: (n) => `Direto em ${n}`,
  untagged: "Sem tags",
  others: "Outras",
  hidden: (n) => `${n} (oculta)`,
};

describe("URL state", () => {
  it("defaults leave the query alone", () => {
    expect(parseSpendingState("/relatorios")).toEqual({ node: 0, trees: [], months: 0, limits: true });
    expect(withSpendingState("/relatorios", { node: 0, trees: [], months: 0, limits: true })).toBe("/relatorios");
    expect(withSpendingState("/relatorios?periodo=este-mes", { node: 0, trees: [], months: 0, limits: true })).toBe(
      "/relatorios?periodo=este-mes",
    );
  });

  it("writes and reads node, trees and months next to the filter keys", () => {
    const path = withSpendingState("/relatorios?periodo=6-meses", { node: 3, trees: [1, 4], months: 24, limits: true });
    expect(path).toBe("/relatorios?periodo=6-meses&no=3&arvores=1%2C4&meses=24");
    expect(parseSpendingState(path)).toEqual({ node: 3, trees: [1, 4], months: 24, limits: true });
  });

  it("replaces its own keys and keeps the order of the others", () => {
    const path = withSpendingState("/relatorios?no=3&tags=1&meses=6", { node: 2, trees: [], months: 0, limits: true });
    expect(path).toBe("/relatorios?tags=1&no=2");
  });

  it("ignores junk", () => {
    expect(parseSpendingState("/relatorios?no=abc&arvores=1,x,,1,0&meses=7")).toEqual({
      node: 0,
      trees: [1],
      months: 0,
      limits: true,
    });
    expect(parseSpendingState("/relatorios?no=-4")).toEqual({ node: 0, trees: [], months: 0, limits: true });
  });

  it("carries the node over a new filter path", () => {
    expect(carrySpendingState("/relatorios?no=2&arvores=1", "/relatorios?periodo=este-mes")).toBe(
      "/relatorios?periodo=este-mes&no=2&arvores=1",
    );
    expect(carrySpendingState("/relatorios", "/relatorios?periodo=este-mes")).toBe("/relatorios?periodo=este-mes");
  });
});

describe("breadcrumb", () => {
  it("runs from the top tree down to the node", () => {
    expect(breadcrumb(3, tags).map((t) => t.name)).toEqual(["Casa", "Mercado", "Feira"]);
    expect(breadcrumb(4, tags).map((t) => t.name)).toEqual(["Lazer"]);
  });

  it("is empty at the top or for an unknown tag", () => {
    expect(breadcrumb(0, tags)).toEqual([]);
    expect(breadcrumb(99, tags)).toEqual([]);
  });

  it("does not loop on a broken tree", () => {
    expect(breadcrumb(1, [tag(1, 2, "A"), tag(2, 1, "B")]).length).toBeLessThanOrEqual(2);
  });

  it("falls back to the top for a node that no longer exists", () => {
    expect(effectiveNode(2, tags)).toBe(2);
    expect(effectiveNode(99, tags)).toBe(0);
  });

  it("flattens the tree", () => {
    const tree = [
      {
        id: 1,
        parentId: 0,
        name: "Casa",
        hidden: false,
        children: [{ id: 2, parentId: 1, name: "Mercado", hidden: true, children: [] }],
      },
    ];
    expect(flattenTags(tree)).toEqual([tag(1, 0, "Casa"), tag(2, 1, "Mercado", true)]);
  });
});

describe("chart window", () => {
  it("follows a filter that spans months", () => {
    expect(chartRange({ from: "2026-05-01", to: "2026-10-31" }, 0)).toEqual({
      from: "2026-05-01",
      to: "2026-10-31",
      months: 6,
    });
  });

  it("is the last 12 months for a one-month filter", () => {
    expect(chartRange({ from: "2026-10-01", to: "2026-10-31" }, 0)).toEqual({
      from: "2025-11-01",
      to: "2026-10-31",
      months: 12,
    });
  });

  it("takes 6, 12 or 24 months ending at the filter's end", () => {
    expect(chartRange({ from: "2026-10-01", to: "2026-10-31" }, 6)).toEqual({
      from: "2026-05-01",
      to: "2026-10-31",
      months: 6,
    });
    expect(chartRange({ from: "2026-01-01", to: "2026-02-28" }, 24)).toEqual({
      from: "2024-03-01",
      to: "2026-02-28",
      months: 24,
    });
  });

  it("caps a very long period at 36 months", () => {
    expect(chartRange({ from: "2015-01-01", to: "2026-10-31" }, 0)).toEqual({
      from: "2023-11-01",
      to: "2026-10-31",
      months: 36,
    });
  });

  it("counts calendar months", () => {
    expect(monthSpan("2026-01-31", "2026-02-01")).toBe(2);
    expect(monthSpan("2025-12-01", "2026-01-31")).toBe(2);
  });
});

const row = (tagId: number, name: string, amount: number, over: Partial<TagRowData> = {}): TagRowData => ({
  tagId,
  name,
  hidden: false,
  hasChildren: false,
  amount,
  count: amount ? 1 : 0,
  ...over,
});
const none = row(0, "", 0);

// Tag 1 Casa (slot 3, child 2 and 5), tag 4 Lazer (slot 6).
const info: TreeInfo = (id) =>
  ({ 1: { rootId: 1, slot: 3 }, 2: { rootId: 1, slot: 3 }, 5: { rootId: 1, slot: 3 }, 4: { rootId: 4, slot: 6 } })[
    id
  ] ?? null;

describe("bars", () => {
  it("colors root bars by the tree's slot whatever the rank, and the drill by tones of it", () => {
    const top: TagBreakdownData = {
      parentId: 0,
      rows: [row(4, "Lazer", 900), row(1, "Casa", 500)],
      direct: none,
      untagged: row(0, "", 10),
      total: 1410,
      count: 3,
    };
    expect(barItems(top, labels, undefined, info).map((i) => i.color)).toEqual([
      "var(--tag-6)",
      "var(--tag-3)",
      NEUTRAL_COLOR,
    ]);
    expect(barItems(top, labels).map((i) => i.color)).toEqual([NEUTRAL_COLOR, NEUTRAL_COLOR, NEUTRAL_COLOR]); // unknown tags: neutral
    const node: TagBreakdownData = {
      parentId: 1,
      rows: [row(2, "Mercado", 900), row(5, "Contas", 300)],
      direct: row(1, "Casa", 300),
      untagged: none,
      total: 1500,
      count: 5,
    };
    const colors = barItems(node, labels, undefined, info).map((i) => i.color);
    expect(colors[0]).toBe("var(--tag-3)");
    expect(new Set(colors).size).toBe(3);
  });

  const top: TagBreakdownData = {
    parentId: 0,
    rows: [row(1, "Casa", 1500, { hasChildren: true }), row(4, "Lazer", 1300, { hidden: true })],
    direct: none,
    untagged: row(0, "", 200),
    total: 2600,
    count: 4,
  };

  it("ranks the roots then adds Sem tags", () => {
    const items = barItems(top, labels);
    expect(items.map((i) => [i.key, i.label, i.value])).toEqual([
      ["tag:1", "Casa", 1500],
      ["tag:4", "Lazer (oculta)", 1300],
      ["untagged", "Sem tags", 200],
    ]);
    expect(barsSum(items)).toBe(3000);
    expect(top.total).toBe(2600); // the distinct total is smaller: a spending sits in two trees
  });

  it("limits the top to the chosen trees", () => {
    expect(barItems(top, labels, [4]).map((i) => i.key)).toEqual(["tag:4", "untagged"]);
    expect(treesShown(top)).toBe(2);
    expect(treesShown(top, [4])).toBe(1);
  });

  it("shows Direto in a node and children plus direct equal the parent", () => {
    const node: TagBreakdownData = {
      parentId: 1,
      rows: [row(2, "Mercado", 900, { hasChildren: true }), row(5, "Contas", 300)],
      direct: row(1, "Casa", 300),
      untagged: none,
      total: 1500,
      count: 5,
    };
    const items = barItems(node, labels);
    expect(items.map((i) => i.label)).toEqual(["Mercado", "Contas", "Direto em Casa"]);
    expect(barsSum(items)).toBe(node.total);
    expect(treesShown(node)).toBe(1);
  });

  it("leaves Direto out when nothing is tagged on the node itself", () => {
    const node: TagBreakdownData = {
      parentId: 1,
      rows: [row(2, "Mercado", 900)],
      direct: row(1, "Casa", 0),
      untagged: none,
      total: 900,
      count: 1,
    };
    expect(barItems(node, labels).map((i) => i.key)).toEqual(["tag:2"]);
  });

  it("reads tag ids from item keys", () => {
    expect(tagIdOfKey("tag:12")).toBe(12);
    expect(tagIdOfKey("direct")).toBeNull();
    expect(tagIdOfKey("untagged")).toBeNull();
  });
});

describe("stacked chart", () => {
  const s = (tagId: number, name: string, amounts: number[], hidden = false): TagSeriesData => ({
    tagId,
    name,
    hidden,
    hasChildren: false,
    amounts,
    total: amounts.reduce((a, b) => a + b, 0),
    count: 1,
  });
  const months = ["2025-12", "2026-01"];

  it("one series per child, then Direto, zero-filled, with year in labels when it spans years", () => {
    const data: TagMonthlyData = {
      parentId: 1,
      months,
      series: [s(2, "Mercado", [100, 0]), s(5, "Contas", [0, 50])],
      direct: s(1, "Casa", [10, 20]),
      untagged: { ...s(0, "", [0, 0]), count: 0 },
      totals: [110, 70],
      total: 180,
      count: 4,
    };
    const { categories, series } = stackedData(data, labels, { info });
    expect(series.map((x) => x.label)).toEqual(["Mercado", "Contas", "Direto em Casa"]);
    expect(categories.map((c) => c.label)).toEqual(["dez/25", "jan/26"]);
    expect(categories[1].values).toEqual({ "tag:2": 0, "tag:5": 50, direct: 20 });
    expect(new Set(series.map((x) => x.color)).size).toBe(3);
    expect(series[0].color).toBe("var(--tag-3)"); // first child: the parent's slot color, then tones
    expect(series[1].color).toBe(tagToneColor(3, 1, 3));
  });

  it("colors root series by the tree's slot, not by rank", () => {
    const data: TagMonthlyData = {
      parentId: 0,
      months: ["2026-01"],
      series: [s(4, "Lazer", [70]), s(1, "Casa", [50])],
      direct: { ...s(0, "", [0]), count: 0 },
      untagged: s(0, "", [3]),
      totals: [123],
      total: 123,
      count: 3,
    };
    const { series } = stackedData(data, labels, { info });
    expect(series.map((x) => x.color)).toEqual(["var(--tag-6)", "var(--tag-3)", NEUTRAL_COLOR]);
  });

  it("merges the tail beyond seven series into Outras and adds Sem tags at the top", () => {
    const many = Array.from({ length: 9 }, (_, i) => s(i + 1, `T${i + 1}`, [10 * (9 - i), 0]));
    const data: TagMonthlyData = {
      parentId: 0,
      months: ["2026-01", "2026-02"],
      series: many,
      direct: { ...s(0, "", [0, 0]), count: 0 },
      untagged: s(0, "", [5, 5]),
      totals: [0, 0],
      total: 0,
      count: 1,
    };
    const { categories, series } = stackedData(data, labels);
    expect(series).toHaveLength(9); // 7 + Outras + Sem tags
    expect(series[7].key).toBe("others");
    expect(categories[0].values.others).toBe(20 + 10);
    expect(categories[0].values.untagged).toBe(5);
    expect(categories[0].label).toBe("jan");
  });

  it("applies the trees filter to the top", () => {
    const data: TagMonthlyData = {
      parentId: 0,
      months: ["2026-01"],
      series: [s(1, "Casa", [5]), s(4, "Lazer", [7])],
      direct: { ...s(0, "", [0]), count: 0 },
      untagged: { ...s(0, "", [0]), count: 0 },
      totals: [12],
      total: 12,
      count: 2,
    };
    expect(stackedData(data, labels, { onlyRoots: [4] }).series.map((x) => x.label)).toEqual(["Lazer"]);
  });
});
