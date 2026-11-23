import { describe, expect, it } from "vitest";
import { limitTagOf, limitsFor, overMonths, stepPath, withLimitColumn } from "./limitLine";

const cat = (key: string, values: Record<string, number>) => ({ key, label: key, values });

describe("limitTagOf", () => {
  it.each([
    [5, [], [], 5],
    [0, [3], [], 3],
    [0, [], [7], 7],
    [0, [1, 2], [], null],
    [0, [], [1, 2], null],
    [0, [], [], null],
  ] as const)("node %s roots %j tags %j", (node, roots, tags, want) =>
    expect(limitTagOf(node, roots, tags)).toBe(want),
  );
});

describe("limits per month", () => {
  const cats = [
    cat("2026-06", { a: 100, b: 50 }),
    cat("2026-07", { a: 300 }),
    cat("2026-08", { a: 10, untagged: 999 }),
    cat("2026-09", { a: 500 }),
  ];
  const limits = limitsFor(cats, [
    { month: "2026-06", planned: 200, budgeted: true },
    { month: "2026-07", planned: 250, budgeted: true },
    { month: "2026-08", planned: 0, budgeted: false },
    { month: "2026-09", planned: 600, budgeted: true },
  ]);

  it("follows each month's own limit, null without one", () => expect(limits).toEqual([200, 250, null, 600]));

  it("counts the months over their own limit, ignoring Sem tags", () => {
    expect(overMonths(cats, limits)).toEqual({ over: [false, true, false, false], months: 3, count: 1 });
  });

  it("adds an empty Limite cell where there was none", () => {
    const table = withLimitColumn(
      { columns: ["Mês", "A"], rows: cats.map((c) => ({ key: c.key, label: c.key, cells: ["x"] })) },
      limits,
      "Limite",
    );
    expect(table.columns).toEqual(["Mês", "A", "Limite"]);
    expect(table.rows[2].cells).toEqual(["x", ""]);
    expect(table.rows[0].cells[1]).toMatch(/R\$\s2,00/);
  });
});

describe("stepPath", () => {
  it("steps between neighbours and breaks where a month has no limit", () => {
    expect(stepPath([{ x0: 0, x1: 10, y: 5 }, { x0: 10, x1: 20, y: 8 }, null, { x0: 30, x1: 40, y: 2 }])).toBe(
      "M0,5 L10,5 L10,5 L10,8 L20,8 M30,2 L40,2",
    );
  });
});
