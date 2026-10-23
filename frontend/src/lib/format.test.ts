import { describe, expect, it } from "vitest";
import { MAX_CENTAVOS, centavosFromDigits, formatBRL, formatSignedField, parseSignedMoney, formatDate, formatMonthLong, formatMonthShort, formatTimestampDate } from "./format";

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
});

describe("dates", () => {
  it("formats a calendar day without time zone drift", () => {
    expect(formatDate("2026-10-20")).toBe("20/10/2026");
    expect(formatDate("2026-01-01")).toBe("01/01/2026");
  });

  it("formats short and long months", () => {
    expect(formatMonthShort("2026-10-20")).toBe("out/2026");
    expect(formatMonthLong("2026-10-20")).toBe("outubro de 2026");
  });

  it("formats an instant as a local calendar day", () => {
    // Midday UTC is the same calendar day in every time zone from UTC-11 to UTC+11.
    expect(formatTimestampDate("2026-10-20T12:00:00Z")).toBe("20/10/2026");
    expect(() => formatTimestampDate("yesterday")).toThrow(RangeError);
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

describe("parseSignedMoney", () => {
  it.each([
    ["", null, false],
    ["1234", 1234, false],
    ["-1234", -1234, true],
    ["−1.250,00", -125000, true],
    ["1.250,00-", -125000, true], // the minus key typed after the digits
    ["−1.250,00-", 125000, false], // typed on a negative field: back to positive
    ["-", 0, true], // a sign before any digit
    ["−-", null, false],
    ["−0,00", 0, true],
    ["-0", 0, true],
    ["R$ -50,00", -5000, true],
  ])("reads %j", (text, value, negative) => {
    const parsed = parseSignedMoney(text);
    expect(parsed).toEqual({ value, negative });
    expect(Object.is(parsed.value, -0)).toBe(false);
  });

  it("clamps to the core limit on both sides", () => {
    expect(parseSignedMoney("-" + "9".repeat(20)).value).toBe(-MAX_CENTAVOS);
  });
});

describe("formatSignedField", () => {
  it.each([
    [null, false, ""],
    [0, false, "0,00"],
    [0, true, "−0,00"],
    [125000, false, "1.250,00"],
    [-125000, true, "−1.250,00"],
  ])("shows %s (negative %s) as %j", (value, negative, expected) => {
    expect(formatSignedField(value, negative)).toBe(expected);
  });
});
