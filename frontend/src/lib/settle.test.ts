import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { settler } from "./settle";

describe("settler", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("fires once, a settle time after the last of a burst", () => {
    const fire = vi.fn();
    const bump = settler(fire, 75, 500, () => Date.now());
    bump();
    vi.advanceTimersByTime(50);
    bump();
    vi.advanceTimersByTime(74);
    expect(fire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(fire).toHaveBeenCalledTimes(1);
  });

  it("fires by the max wait even when events keep coming", () => {
    const fire = vi.fn();
    const bump = settler(fire, 75, 500, () => Date.now());
    for (let t = 0; t < 600; t += 50) {
      bump();
      vi.advanceTimersByTime(50);
    }
    expect(fire).toHaveBeenCalledTimes(1); // at the 500 ms cap; the last events wait their own 75 ms
  });

  it("starts a new window after firing", () => {
    const fire = vi.fn();
    const bump = settler(fire, 75, 500, () => Date.now());
    bump();
    vi.advanceTimersByTime(75);
    bump();
    vi.advanceTimersByTime(75);
    expect(fire).toHaveBeenCalledTimes(2);
  });
});
