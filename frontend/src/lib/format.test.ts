import { afterEach, describe, expect, it } from "vitest";
import { setLocale } from "./paraglide/runtime";
import {
  MAX_CENTAVOS,
  centavosFromDigits,
  formatBRL,
  formatMoney,
  formatCount,
  formatDate,
  formatMonthLong,
  formatDayMonth,
  formatMonthAbbrev,
  formatMonthShort,
  formatBytes,
  formatTimestampDate,
  formatTimestampDateTime,
} from "./format";

afterEach(() => {
  setLocale("pt-BR", { reload: false });
});

const nb = " ";

describe("formatBRL", () => {
  it.each([
    [0, `R$${nb}0,00`],
    [5, `R$${nb}0,05`],
    [100, `R$${nb}1,00`],
    [123456, `R$${nb}1.234,56`],
    [-28743, `−R$${nb}287,43`],
    [100000000, `R$${nb}1.000.000,00`],
  ])("formats %i centavos", (centavos, expected) => {
    expect(formatBRL(centavos)).toBe(expected);
  });

  it("shows a plus sign only when asked", () => {
    expect(formatBRL(1050)).toBe(`R$${nb}10,50`);
    expect(formatBRL(1050, { sign: true })).toBe(`+R$${nb}10,50`);
    expect(formatBRL(0, { sign: true })).toBe(`R$${nb}0,00`);
  });

  it("can omit the currency symbol", () => {
    expect(formatBRL(-210000, { symbol: false })).toBe("−2.100,00");
  });

  it("never uses a hyphen-minus", () => {
    expect(formatBRL(-1)).not.toContain("-");
  });

  it("formats USD ($), 0-decimal (JPY), and 3-decimal (BHD) currencies across locales", () => {
    expect(formatMoney(123456, "USD")).toBe(`$${nb}1.234,56`);
    expect(formatMoney(-123456, "USD", { sign: true })).toBe(`−$${nb}1.234,56`);
    expect(formatMoney(1500, "JPY")).toBe(`¥${nb}1.500`);
    expect(formatMoney(12345, "BHD")).toBe(`BHD${nb}12,345`);
    setLocale("en", { reload: false });
    expect(formatMoney(123456, "USD")).toBe(`$${nb}1,234.56`);
    expect(formatMoney(1500, "JPY")).toBe(`¥${nb}1,500`);
    expect(formatMoney(12345, "BHD")).toBe(`BHD${nb}12.345`);
  });
});

describe("dates", () => {
  it("formats a calendar day without time zone drift", () => {
    expect(formatDate("2026-10-20")).toBe("20/10/2026");
    expect(formatDate("2026-01-01")).toBe("01/01/2026");
  });

  it("formats short and long months", () => {
    expect(formatMonthShort("2026-10-20")).toBe("out/2026");
    expect(formatMonthAbbrev("2026-10-20")).toBe("out");
    expect(formatDayMonth("2026-10-20")).toBe("20/10");
    expect(formatMonthLong("2026-10-20")).toBe("outubro de 2026");
  });

  it("formats an instant as a local calendar day", () => {
    // Midday UTC is the same calendar day in every time zone from UTC-11 to UTC+11.
    expect(formatTimestampDate("2026-10-20T12:00:00Z")).toBe("20/10/2026");
    expect(() => formatTimestampDate("yesterday")).toThrow(RangeError);
    expect(formatTimestampDateTime("2026-10-20T12:00:00Z")).toMatch(/^20\/10\/2026 \d{2}:\d{2}$/);
    expect(() => formatTimestampDateTime("yesterday")).toThrow(RangeError);
  });

  it("rejects malformed input", () => {
    expect(() => formatDate("20/10/2026")).toThrow(RangeError);
  });
});

describe("centavosFromDigits", () => {
  it.each([
    ["", null],
    ["abc", null],
    ["0", 0],
    ["5", 5],
    ["1234", 1234],
    ["R$ 1.234,56", 123456],
    ["1234.56", 123456],
    ["007", 7],
  ])("reads %j", (text, expected) => {
    expect(centavosFromDigits(text)).toBe(expected);
  });

  it("clamps to the core limit", () => {
    expect(centavosFromDigits("9".repeat(20))).toBe(MAX_CENTAVOS);
  });
});

describe("formatBytes", () => {
  it("picks a readable unit", () => {
    expect(formatBytes(812)).toBe("812 B");
    expect(formatBytes(184_320)).toBe("180 KB");
    expect(formatBytes(1_258_291)).toBe("1,2 MB");
  });
});

describe("English locale formatting", () => {
  it("formats amounts, dates, counts and file sizes in en", () => {
    setLocale("en", { reload: false });
    expect(formatBRL(123456)).toBe(`R$${nb}1,234.56`);
    expect(formatBRL(-28743)).toBe(`−R$${nb}287.43`);
    expect(formatBRL(1050, { sign: true })).toBe(`+R$${nb}10.50`);
    expect(formatDate("2026-10-20")).toBe("10/20/2026");
    expect(formatMonthShort("2026-10-20")).toBe("Oct 2026");
    expect(formatMonthAbbrev("2026-10-20")).toBe("Oct");
    expect(formatDayMonth("2026-10-20")).toBe("10/20");
    expect(formatMonthLong("2026-10-20")).toBe("October 2026");
    expect(formatTimestampDate("2026-10-20T12:00:00Z")).toBe("10/20/2026");
    expect(formatBytes(1_258_291)).toBe("1.2 MB");
    expect(formatCount(10001)).toBe("10,001");
  });
});
