import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { leaveWatch } from "./fileDrag";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

it("reports a drag that left only when no dragover follows", () => {
  const gone = vi.fn();
  const watch = leaveWatch(gone);

  watch.left();
  watch.stayed();
  vi.advanceTimersByTime(500);
  expect(gone).not.toHaveBeenCalled();

  watch.left();
  vi.advanceTimersByTime(500);
  expect(gone).toHaveBeenCalledOnce();
});
