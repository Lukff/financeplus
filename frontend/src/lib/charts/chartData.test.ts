import { afterEach, describe, expect, it } from "vitest";
import { setLocale } from "$lib/paraglide/runtime";
import {
  barListTable,
  categoryTable,
  formatAxisReais,
  formatAxisReaisValue,
  formatShare,
  hasData,
  nextIndex,
  plotRows,
  type BarListItem,
  type ChartCategory,
  type ChartSeries,
} from "./chartData";

const nb = String.fromCharCode(0xa0);

afterEach(() => {
  setLocale("pt-BR", { reload: false });
});

const series: ChartSeries[] = [
  { key: "in", label: "Recebi", color: "var(--tag-1)" },
  { key: "out", label: "Gastei", color: "var(--tag-2)" },
];
const categories: ChartCategory[] = [
  { key: "2026-09", label: "set", values: { in: 500000, out: 123456 } },
  { key: "2026-10", label: "out", values: { in: 0 } },
];

describe("formatAxisReais", () => {
  it.each([
    [0, "0"],
    [100, "1"],
    [125000, "1.250"],
    [123456, "1.235"],
    [-250000, "−2.500"],
    [49, "0"],
    [-49, "0"],
  ])("%i centavos -> %s", (centavos, text) => {
    expect(formatAxisReais(centavos)).toBe(text);
  });
  it("never uses a hyphen for negatives", () => {
    expect(formatAxisReais(-100000)).not.toContain("-");
    expect(formatAxisReais(-100000).startsWith("−")).toBe(true);
  });
  it("formats reais directly", () => {
    expect(formatAxisReaisValue(2500)).toBe("2.500");
    expect(formatAxisReaisValue(-10)).toBe("−10");
  });
});

describe("formatShare", () => {
  it("is a pt-BR percentage with at most one decimal", () => {
    expect(formatShare(1, 3).replace(/\s/g, "")).toBe("33,3%");
    expect(formatShare(1, 2).replace(/\s/g, "")).toBe("50%");
  });
  it("is zero without a total", () => {
    expect(formatShare(5, 0).replace(/\s/g, "")).toBe("0%");
  });
  it("formats axis ticks and share in English", () => {
    setLocale("en", { reload: false });
    expect(formatAxisReais(125000)).toBe("1,250");
    expect(formatShare(1, 3).replace(/\s/g, "")).toBe("33.3%");
  });
});

describe("plotRows", () => {
  it("converts centavos to reais and fills missing series with zero", () => {
    expect(plotRows(categories, series)).toEqual([
      { key: "2026-09", label: "set", in: 5000, out: 1234.56 },
      { key: "2026-10", label: "out", in: 0, out: 0 },
    ]);
  });
});

describe("hasData", () => {
  it("is false when everything is zero or missing", () => {
    expect(hasData([], series)).toBe(false);
    expect(hasData([{ key: "a", label: "a", values: {} }], series)).toBe(false);
  });
  it("is true with any nonzero value, negative included", () => {
    expect(hasData(categories, series)).toBe(true);
    expect(hasData([{ key: "a", label: "a", values: { out: -5 } }], series)).toBe(true);
  });
});

describe("categoryTable", () => {
  it("has one row per category and one column per series", () => {
    const table = categoryTable(categories, series, "Mês");
    expect(table.columns).toEqual(["Mês", "Recebi", "Gastei"]);
    expect(table.rows).toEqual([
      { key: "2026-09", label: "set", cells: [`R$${nb}5.000,00`, `R$${nb}1.234,56`] },
      { key: "2026-10", label: "out", cells: [`R$${nb}0,00`, `R$${nb}0,00`] },
    ]);
  });
  it("adds a total column only with several series", () => {
    const withTotal = categoryTable(categories, series, "Mês", { totalLabel: "Total" });
    expect(withTotal.columns).toEqual(["Mês", "Recebi", "Gastei", "Total"]);
    expect(withTotal.rows[0].cells[2]).toBe(`R$${nb}6.234,56`);
    const single = categoryTable(categories, [series[0]], "Mês", { totalLabel: "Total" });
    expect(single.columns).toEqual(["Mês", "Recebi"]);
  });
  it("uses the minus sign for negative values", () => {
    const table = categoryTable([{ key: "a", label: "a", values: { in: -1000 } }], [series[0]], "Mês");
    expect(table.rows[0].cells[0]).toBe(`−R$${nb}10,00`);
  });
});

describe("barListTable", () => {
  const items: BarListItem[] = [
    { key: "a", label: "Mercado", value: 30000 },
    { key: "b", label: "Transporte", value: 10000 },
  ];
  it("lists value and share of the total", () => {
    const table = barListTable(items, { label: "Tag", value: "Valor", share: "Parte" });
    expect(table.columns).toEqual(["Tag", "Valor", "Parte"]);
    expect(table.rows[0].label).toBe("Mercado");
    expect(table.rows[0].cells[0]).toBe(`R$${nb}300,00`);
    expect(table.rows[0].cells[1].replace(/\s/g, "")).toBe("75%");
    expect(table.rows[1].cells[1].replace(/\s/g, "")).toBe("25%");
  });
  it("accepts an explicit total (items are a part of something bigger)", () => {
    const table = barListTable(items, { label: "Tag", value: "Valor", share: "Parte" }, 80000);
    expect(table.rows[0].cells[1].replace(/\s/g, "")).toBe("37,5%");
  });
});

describe("nextIndex", () => {
  it("steps with the arrow keys and stops at the ends", () => {
    expect(nextIndex("ArrowRight", 0, 3)).toBe(1);
    expect(nextIndex("ArrowRight", 2, 3)).toBe(2);
    expect(nextIndex("ArrowLeft", 1, 3)).toBe(0);
    expect(nextIndex("ArrowLeft", 0, 3)).toBe(0);
    expect(nextIndex("ArrowDown", 0, 3)).toBe(1);
    expect(nextIndex("ArrowUp", 2, 3)).toBe(1);
  });
  it("starts at the first item going forward and the last going back", () => {
    expect(nextIndex("ArrowRight", null, 4)).toBe(0);
    expect(nextIndex("ArrowLeft", null, 4)).toBe(3);
  });
  it("jumps with Home and End", () => {
    expect(nextIndex("Home", 2, 5)).toBe(0);
    expect(nextIndex("End", 2, 5)).toBe(4);
  });
  it("ignores other keys and empty lists", () => {
    expect(nextIndex("a", 1, 3)).toBeNull();
    expect(nextIndex("ArrowRight", null, 0)).toBeNull();
  });
});
