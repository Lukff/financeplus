import { afterEach, describe, expect, it } from "vitest";
import { setLocale } from "./paraglide/runtime";
import {
  clampISO,
  displayDate,
  isCompleteDateText,
  monthGrid,
  parseDateText,
  shiftDays,
  shiftMonths,
} from "./dateInput";

afterEach(() => {
  setLocale("pt-BR", { reload: false });
});

const today = "2026-11-13";

describe("parseDateText", () => {
  it.each([
    ["", ""],
    ["   ", ""],
    ["19", "2026-11-19"],
    ["19/10", "2026-10-19"],
    ["19/10/2026", "2026-10-19"],
    ["19/10/26", "2026-10-19"],
    ["1-2-2027", "2027-02-01"],
    ["01.02.2027", "2027-02-01"],
    ["29/02/2028", "2028-02-29"],
    ["2026-10-19", "2026-10-19"],
  ])("%j -> %j", (text, want) => {
    expect(parseDateText(text, today)).toBe(want);
  });

  it.each(["31/11", "29/02/2027", "0/10", "10/13", "abc", "10/10/202", "1/2/3/4", "19/10/2026x", "2026-02-30"])(
    "%j is not a date",
    (text) => {
      expect(parseDateText(text, today)).toBeNull();
    },
  );
});

describe("steps and display", () => {
  it("shifts days across months and years", () => {
    expect(shiftDays("2026-12-31", 1)).toBe("2027-01-01");
    expect(shiftDays("2026-03-01", -1)).toBe("2026-02-28");
  });

  it("shifts months and keeps the day inside the month", () => {
    expect(shiftMonths("2026-01-31", 1)).toBe("2026-02-28");
    expect(shiftMonths("2026-01-15", -1)).toBe("2025-12-15");
    expect(shiftMonths("2026-12-10", 1)).toBe("2027-01-10");
  });

  it("clamps to min and max", () => {
    expect(clampISO("2026-01-01", "2026-02-01", "")).toBe("2026-02-01");
    expect(clampISO("2026-05-01", undefined, "2026-04-30")).toBe("2026-04-30");
    expect(clampISO("2026-03-01", "2026-02-01", "2026-04-30")).toBe("2026-03-01");
  });

  it("displays dd/mm/aaaa", () => {
    expect(displayDate("2026-10-19")).toBe("19/10/2026");
    expect(displayDate("")).toBe("");
  });
});

describe("monthGrid", () => {
  it("starts on Sunday and fills whole weeks", () => {
    const grid = monthGrid("2026-10-19"); // 01/10/2026 is a Thursday
    expect(grid.length % 7).toBe(0);
    expect(grid[0]).toEqual({ iso: "2026-09-27", day: 27, out: true });
    expect(grid[4]).toEqual({ iso: "2026-10-01", day: 1, out: false });
    expect(grid.filter((d) => !d.out)).toHaveLength(31);
    expect(grid.at(-1)).toEqual({ iso: "2026-10-31", day: 31, out: false }); // a Saturday: no filler
    const nov = monthGrid("2026-11-01"); // starts on a Sunday, ends on a Monday
    expect(nov[0].iso).toBe("2026-11-01");
    expect(nov.at(-1)).toEqual({ iso: "2026-12-05", day: 5, out: true });
  });
});

describe("isCompleteDateText", () => {
  it("is true only for a full date", () => {
    expect(isCompleteDateText("19/10/2026")).toBe(true);
    expect(isCompleteDateText("2026-10-19")).toBe(true);
    expect(isCompleteDateText("19/10")).toBe(false);
    expect(isCompleteDateText("19/10/20")).toBe(false);
  });
});

describe("English MM/DD/YYYY dates", () => {
  it("displays and parses MM/DD/YYYY when locale is en", () => {
    setLocale("en", { reload: false });
    expect(displayDate("2026-10-19")).toBe("10/19/2026");
    expect(parseDateText("10/19/2026", today)).toBe("2026-10-19");
    expect(parseDateText("10/19/26", today)).toBe("2026-10-19");
    expect(parseDateText("10/19", today)).toBe("2026-10-19");
    expect(parseDateText("19", today)).toBe("2026-11-19");
    expect(parseDateText("2026-10-19", today)).toBe("2026-10-19");
    expect(parseDateText("19/10/2026", today)).toBeNull();
  });
});
