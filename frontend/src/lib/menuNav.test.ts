import { describe, expect, it } from "vitest";
import { menuPlacement, nextMenuIndex } from "./menuNav";

describe("nextMenuIndex", () => {
  it.each([
    ["ArrowDown", -1, 3, 0],
    ["ArrowDown", 0, 3, 1],
    ["ArrowDown", 2, 3, 0],
    ["ArrowUp", -1, 3, 2],
    ["ArrowUp", 0, 3, 2],
    ["ArrowUp", 2, 3, 1],
    ["Home", 2, 3, 0],
    ["End", 0, 3, 2],
  ])("%s from %i of %i goes to %i", (key, current, count, expected) => {
    expect(nextMenuIndex(key, current, count)).toBe(expected);
  });

  it("ignores other keys and empty menus", () => {
    expect(nextMenuIndex("a", 0, 3)).toBeNull();
    expect(nextMenuIndex("ArrowDown", 0, 0)).toBeNull();
  });
});

describe("menuPlacement", () => {
  const viewport = { width: 1000, height: 600 };
  const size = { width: 200, height: 120 };

  it("opens under the trigger, right edges aligned", () => {
    expect(menuPlacement({ top: 100, bottom: 130, right: 500 }, size, viewport)).toEqual({ top: 134, left: 300 });
  });

  it("flips above when there is no room below", () => {
    expect(menuPlacement({ top: 540, bottom: 570, right: 500 }, size, viewport)).toEqual({ top: 416, left: 300 });
  });

  it("stays inside the viewport sideways", () => {
    expect(menuPlacement({ top: 10, bottom: 40, right: 100 }, size, viewport).left).toBe(8);
    expect(menuPlacement({ top: 10, bottom: 40, right: 1200 }, size, viewport).left).toBe(792);
  });
});
