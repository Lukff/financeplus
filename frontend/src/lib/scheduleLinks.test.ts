import { describe, expect, it } from "vitest";
import { scheduleAccountId, scheduleIdFromPath, schedulePath } from "./scheduleLinks";

describe("schedule links", () => {
  it("round-trips the schedule id", () => {
    expect(schedulePath(7)).toBe("/planejar?agendamento=7");
    expect(scheduleIdFromPath(schedulePath(7))).toBe(7);
  });

  it.each([
    "/planejar",
    "/planejar?agendamento=",
    "/planejar?agendamento=0",
    "/planejar?agendamento=x1",
    "/planejar?aba=orcamento",
  ])("ignores %s", (path) => {
    expect(scheduleIdFromPath(path)).toBeNull();
  });

  it("picks the real account of the schedule", () => {
    expect(scheduleAccountId({ kind: "expense", fromId: 3, toId: 9 })).toBe(3);
    expect(scheduleAccountId({ kind: "income", fromId: 9, toId: 3 })).toBe(3);
    expect(scheduleAccountId({ kind: "transfer", fromId: 3, toId: 4 })).toBe(3);
  });
});
