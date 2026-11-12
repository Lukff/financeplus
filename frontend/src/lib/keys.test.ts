import { describe, expect, it } from "vitest";
import { keyLabel, matches, parseSpec } from "./keys";

const ev = (key: string, mods: { ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean } = {}) => ({
  key,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  ...mods,
});

describe("matches", () => {
  it("requires Shift only when the spec has it", () => {
    const spec = parseSpec("ctrl+shift+l");
    expect(matches({ ...ev("L", { ctrlKey: true }), shiftKey: true }, spec)).toBe(true);
    expect(matches(ev("l", { ctrlKey: true }), spec)).toBe(false);
    expect(matches({ ...ev("b", { ctrlKey: true }), shiftKey: true }, parseSpec("ctrl+b"))).toBe(true);
  });

  it("matches a ctrl chord, case-insensitively", () => {
    expect(matches(ev("b", { ctrlKey: true }), parseSpec("ctrl+b"))).toBe(true);
    expect(matches(ev("B", { ctrlKey: true }), parseSpec("ctrl+b"))).toBe(true);
  });

  it("treats Cmd as Ctrl", () => {
    expect(matches(ev("1", { metaKey: true }), parseSpec("ctrl+1"))).toBe(true);
  });

  it("does not fire a bare-key shortcut when ctrl is held, nor the reverse", () => {
    expect(matches(ev("?", { ctrlKey: true }), parseSpec("?"))).toBe(false);
    expect(matches(ev("b"), parseSpec("ctrl+b"))).toBe(false);
  });

  it("matches a shifted symbol", () => {
    expect(matches(ev("?"), parseSpec("?"))).toBe(true);
  });

  it("rejects a different key", () => {
    expect(matches(ev("c", { ctrlKey: true }), parseSpec("ctrl+b"))).toBe(false);
  });
});

describe("keyLabel", () => {
  it("builds fp-kbd text", () => {
    expect(keyLabel("ctrl+b")).toBe("Ctrl B");
    expect(keyLabel("ctrl+enter")).toBe("Ctrl Enter");
    expect(keyLabel("?")).toBe("?");
  });
});
