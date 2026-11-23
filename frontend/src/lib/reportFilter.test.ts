import { describe, expect, it } from "vitest";
import {
  defaultFilter,
  isFiltered,
  isValidDate,
  parseReportPath,
  periodRange,
  reportsPath,
  tabUsesTags,
  toQuery,
  toServiceFilter,
  withCustomRange,
  withPeriod,
  type ReportFilterState,
} from "./reportFilter";

describe("periodRange", () => {
  it("covers whole calendar months", () => {
    expect(periodRange("este-mes", "2026-10-28")).toEqual({ from: "2026-10-01", to: "2026-10-31" });
    expect(periodRange("mes-passado", "2026-10-28")).toEqual({ from: "2026-09-01", to: "2026-09-30" });
    expect(periodRange("3-meses", "2026-10-28")).toEqual({ from: "2026-08-01", to: "2026-10-31" });
    expect(periodRange("12-meses", "2026-10-28")).toEqual({ from: "2025-11-01", to: "2026-10-31" });
    expect(periodRange("este-ano", "2026-10-28")).toEqual({ from: "2026-01-01", to: "2026-10-31" });
    expect(periodRange("personalizado", "2026-10-28")).toBeNull();
  });

  it("handles month ends of 28, 29, 30 and 31 days", () => {
    expect(periodRange("este-mes", "2026-02-10")?.to).toBe("2026-02-28");
    expect(periodRange("este-mes", "2028-02-10")?.to).toBe("2028-02-29");
    expect(periodRange("este-mes", "2026-04-30")?.to).toBe("2026-04-30");
    expect(periodRange("este-mes", "2026-12-31")?.to).toBe("2026-12-31");
  });

  it("crosses the year boundary going back", () => {
    expect(periodRange("mes-passado", "2026-01-15")).toEqual({ from: "2025-12-01", to: "2025-12-31" });
    expect(periodRange("3-meses", "2026-02-01")).toEqual({ from: "2025-12-01", to: "2026-02-28" });
    expect(periodRange("12-meses", "2026-01-31")).toEqual({ from: "2025-02-01", to: "2026-01-31" });
    expect(periodRange("6-meses", "2026-03-05")).toEqual({ from: "2025-10-01", to: "2026-03-31" });
  });

  it("uses the leap day when the range ends in February of a leap year", () => {
    expect(periodRange("mes-passado", "2028-03-31")).toEqual({ from: "2028-02-01", to: "2028-02-29" });
    expect(periodRange("este-ano", "2028-02-29")).toEqual({ from: "2028-01-01", to: "2028-02-29" });
    expect(periodRange("mes-passado", "2100-03-01")).toEqual({ from: "2100-02-01", to: "2100-02-28" });
  });
});

describe("isValidDate", () => {
  it("accepts real days only", () => {
    expect(isValidDate("2028-02-29")).toBe(true);
    expect(isValidDate("2026-02-29")).toBe(false);
    expect(isValidDate("2026-13-01")).toBe(false);
    expect(isValidDate("2026-1-1")).toBe(false);
    expect(isValidDate("")).toBe(false);
    expect(isValidDate(null)).toBe(false);
  });
});

describe("withPeriod and withCustomRange", () => {
  const today = "2026-10-28";
  it("a shortcut replaces the range, a custom one keeps it", () => {
    const base = defaultFilter(today);
    expect(withPeriod(base, "este-mes", today)).toMatchObject({
      period: "este-mes",
      from: "2026-10-01",
      to: "2026-10-31",
    });
    expect(withPeriod(base, "personalizado", today)).toMatchObject({
      period: "personalizado",
      from: base.from,
      to: base.to,
    });
  });

  it("rejects an invalid or reversed custom range", () => {
    const base = defaultFilter(today);
    expect(withCustomRange(base, "2026-03-01", "2026-02-01")).toBeNull();
    expect(withCustomRange(base, "2026-02-30", "2026-03-01")).toBeNull();
    expect(withCustomRange(base, "", "2026-03-01")).toBeNull();
    expect(withCustomRange(base, "2026-03-01", "2026-03-01")).toMatchObject({
      period: "personalizado",
      from: "2026-03-01",
      to: "2026-03-01",
    });
  });
});

describe("URL query", () => {
  const today = "2026-10-28";

  it("the default filter has an empty query and the bare path", () => {
    expect(toQuery("gastos", defaultFilter(today))).toBe("");
    expect(reportsPath("gastos", defaultFilter(today))).toBe("/relatorios");
  });

  it("round trips every field", () => {
    const filters: ReportFilterState[] = [
      { ...defaultFilter(today), tagIds: [3, 7], accountIds: [12], includeUntagged: true },
      withPeriod(defaultFilter(today), "mes-passado", today),
      {
        ...defaultFilter(today),
        period: "personalizado",
        from: "2028-02-01",
        to: "2028-02-29",
        tagIds: [1],
        accountIds: [],
        includeUntagged: false,
      },
    ];
    for (const filter of filters) {
      for (const tab of ["gastos", "comparar", "patrimonio", "caixa"] as const) {
        expect(parseReportPath(reportsPath(tab, filter), today)).toEqual({ tab, filter });
      }
    }
  });

  it("writes the expected query parameter names", () => {
    const custom = {
      ...defaultFilter(today),
      period: "personalizado" as const,
      from: "2026-01-05",
      to: "2026-02-10",
      tagIds: [4, 9],
      accountIds: [2],
      includeUntagged: true,
    };
    expect(toQuery("comparar", custom)).toBe(
      "aba=comparar&periodo=personalizado&de=2026-01-05&ate=2026-02-10&tags=4%2C9&contas=2&sem-tags=1",
    );
  });

  it("a shortcut follows today, so the same link on another day moves", () => {
    const path = reportsPath("gastos", withPeriod(defaultFilter(today), "este-mes", today));
    expect(parseReportPath(path, "2026-11-02").filter).toMatchObject({ from: "2026-11-01", to: "2026-11-30" });
  });

  it("falls back to the default on invalid input", () => {
    const base = defaultFilter(today);
    expect(parseReportPath("/relatorios?aba=nada&periodo=ontem", today)).toEqual({ tab: "gastos", filter: base });
    expect(parseReportPath("/relatorios?periodo=personalizado&de=2026-05-01&ate=2026-04-01", today).filter).toEqual({
      ...base,
      period: base.period,
    });
    expect(parseReportPath("/relatorios?periodo=personalizado&de=abc&ate=2026-04-01", today).filter).toEqual(base);
    expect(parseReportPath("/relatorios?periodo=personalizado", today).filter).toEqual(base);
    expect(parseReportPath("/relatorios?tags=a,1,-2,0,3,1,,1.5&contas=x", today).filter).toMatchObject({
      tagIds: [1, 3],
      accountIds: [],
    });
    expect(parseReportPath("/relatorios?sem-tags=2", today).filter.includeUntagged).toBe(false);
    expect(parseReportPath("/relatorios", today)).toEqual({ tab: "gastos", filter: base });
    expect(parseReportPath("", today)).toEqual({ tab: "gastos", filter: base });
  });

  it("a bare range counts as a custom period", () => {
    expect(parseReportPath("/relatorios?de=2026-03-01&ate=2026-03-31", today).filter).toMatchObject({
      period: "personalizado",
      from: "2026-03-01",
      to: "2026-03-31",
    });
  });
});

describe("isFiltered and toServiceFilter", () => {
  const today = "2026-10-28";

  it("detects anything that differs from the default", () => {
    const base = defaultFilter(today);
    expect(isFiltered(base, today)).toBe(false);
    expect(isFiltered({ ...base, tagIds: [1] }, today)).toBe(true);
    expect(isFiltered({ ...base, includeUntagged: true }, today)).toBe(true);
    expect(isFiltered(withPeriod(base, "este-mes", today), today)).toBe(true);
  });

  it("maps to the service filter and drops tags on tabs that ignore them", () => {
    const filter = { ...defaultFilter(today), tagIds: [2, 5], accountIds: [8], includeUntagged: true };
    expect(toServiceFilter(filter)).toEqual({
      from: "2025-11-01",
      to: "2026-10-31",
      tagIds: [2, 5],
      accountIds: [8],
      includeUntagged: true,
    });
    expect(toServiceFilter(filter, { tags: false })).toEqual({
      from: "2025-11-01",
      to: "2026-10-31",
      tagIds: [],
      accountIds: [8],
      includeUntagged: false,
    });
    expect(tabUsesTags("gastos")).toBe(true);
    expect(tabUsesTags("patrimonio")).toBe(false);
  });
});

describe("net worth periods (24 months, tudo) and legacy meses parameter", () => {
  const day = "2026-10-28";
  it("24-meses and tudo are ranges ending this month", () => {
    expect(periodRange("24-meses", day)).toEqual({ from: "2024-11-01", to: "2026-10-31" });
    expect(periodRange("tudo", day)).toEqual({ from: "", to: "2026-10-31" });
  });

  it("maps meses onto the shared period on the net worth tab only when no period is given", () => {
    const at = (path: string) => parseReportPath(path, day).filter;
    expect(at("/relatorios?aba=patrimonio&meses=6").period).toBe("6-meses");
    expect(at("/relatorios?aba=patrimonio&meses=12").period).toBe("12-meses");
    expect(at("/relatorios?aba=patrimonio&meses=24")).toMatchObject({ period: "24-meses", from: "2024-11-01" });
    expect(at("/relatorios?aba=patrimonio&meses=todos")).toMatchObject({ period: "tudo", from: "" });
    expect(at("/relatorios?aba=patrimonio&meses=7").period).toBe("12-meses");
    expect(at("/relatorios?aba=patrimonio&periodo=3-meses&meses=24").period).toBe("3-meses");
    // The spending tab has its own `meses`; it never touches the period.
    expect(at("/relatorios?aba=gastos&meses=6").period).toBe("12-meses");
  });

  it("24-meses and tudo exist only on the net worth tab", () => {
    expect(parseReportPath("/relatorios?aba=patrimonio&periodo=tudo", day).filter.period).toBe("tudo");
    expect(parseReportPath("/relatorios?aba=gastos&periodo=tudo", day).filter.period).toBe("12-meses");
    expect(parseReportPath("/relatorios?aba=caixa&periodo=24-meses", day).filter.period).toBe("12-meses");
  });
});
