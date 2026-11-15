import { describe, expect, it } from "vitest";
import { toastsToDrop } from "./toastLimit";

describe("toastsToDrop", () => {
  it("drops the oldest toast that closes by itself before one that waits", () => {
    expect(toastsToDrop([1, 2, 3, 4], 3, (id) => id !== 1)).toEqual([2]);
  });
  it("drops the oldest when every toast waits", () => {
    expect(toastsToDrop([1, 2, 3, 4], 3, () => false)).toEqual([1]);
  });
  it("never drops the toast just pushed, even when every older one waits", () => {
    expect(toastsToDrop([1, 2, 3, 4], 3, (id) => id === 4)).toEqual([1]);
  });
  it("drops nothing under the limit", () => {
    expect(toastsToDrop([1, 2], 3, () => true)).toEqual([]);
  });
  it("keeps the newest toast even when max is zero", () => {
    expect(toastsToDrop([1, 2], 0, () => false)).toEqual([1]);
  });
});
