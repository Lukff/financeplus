import { describe, expect, it } from "vitest";
import { keyLabel, matches, parseSpec, specFromEvent } from "./keys";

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

describe("specFromEvent", () => {
  const key = (
    k: string,
    mods: { ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean; shiftKey?: boolean } = {},
  ) => ({
    key: k,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    ...mods,
  });
  it.each([
    [key("n"), "n"],
    [key("N", { shiftKey: true }), "shift+n"],
    [key("k", { ctrlKey: true }), "ctrl+k"],
    [key("K", { metaKey: true, shiftKey: true }), "ctrl+shift+k"],
    [key("1", { ctrlKey: true, altKey: true }), "ctrl+alt+1"],
    [key("?", { shiftKey: true }), "?"],
    [key("/"), "/"],
    [key("F2"), "f2"],
    [key("Control", { ctrlKey: true }), null],
    [key("Shift", { shiftKey: true }), null],
    [key("Escape"), null],
    [key(" "), null],
    [key("Tab"), null],
    [key("Enter"), null],
    [key("Dead"), null],
  ])("%j -> %s", (event, spec) => {
    expect(specFromEvent(event)).toBe(spec);
  });

  it("round-trips with matches", () => {
    const event = key("L", { ctrlKey: true, shiftKey: true });
    expect(matches(event, parseSpec(specFromEvent(event)!))).toBe(true);
  });

  it("reads AltGr (Ctrl+Alt on Windows) as Ctrl+Alt and the physical key, not the character it types", () => {
    const altGr = (k: string, code: string) => ({
      key: k,
      code,
      ctrlKey: false,
      metaKey: false,
      altKey: false,
      shiftKey: false,
      getModifierState: (m: string) => m === "AltGraph",
    });
    expect(specFromEvent(altGr("ñ", "KeyN"))).toBe("ctrl+alt+n");
    expect(specFromEvent(altGr("²", "Digit2"))).toBe("ctrl+alt+2");
    expect(matches(altGr("ñ", "KeyN"), parseSpec("ctrl+alt+n"))).toBe(true);
    expect(matches(altGr("ñ", "KeyN"), parseSpec("n"))).toBe(false);
  });
});
