import { describe, expect, it } from "vitest";
import { conflictOf, keysFor, parseOverrides, withKey, withoutOverride } from "./shortcutKeys";

const list = [
  { id: "entry.new", keys: "n" },
  { id: "import", keys: "i" },
  { id: "command-bar", keys: "ctrl+k" },
];

describe("shortcut overrides", () => {
  it("reads the stored text, unreadable as nothing", () => {
    expect(parseOverrides('{"import":"ctrl+i","entry.new":""}')).toEqual({ import: "ctrl+i", "entry.new": "" });
    expect(parseOverrides("nope")).toEqual({});
    expect(parseOverrides(undefined)).toEqual({});
  });

  it("uses the user's key, an empty one too, else the default", () => {
    expect(keysFor("import", "i", { import: "ctrl+i" })).toBe("ctrl+i");
    expect(keysFor("import", "i", { import: "" })).toBe("");
    expect(keysFor("import", "i", {})).toBe("i");
  });

  it("finds the shortcut that already has a key, by the key in force", () => {
    expect(conflictOf(list, {}, "import", "n")).toBe("entry.new");
    expect(conflictOf(list, { "entry.new": "x" }, "import", "n")).toBeNull();
    expect(conflictOf(list, {}, "import", "i")).toBeNull();
    expect(conflictOf(list, {}, "import", "")).toBeNull();
  });

  it("stores only what differs from the default and takes a key from another shortcut", () => {
    expect(JSON.parse(withKey(list, {}, "import", "ctrl+i"))).toEqual({ import: "ctrl+i" });
    expect(JSON.parse(withKey(list, { import: "ctrl+i" }, "import", "i"))).toEqual({});
    expect(JSON.parse(withKey(list, {}, "import", "n", "entry.new"))).toEqual({ import: "n", "entry.new": "" });
  });

  it("puts one key back", () => {
    expect(JSON.parse(withoutOverride({ import: "x", "entry.new": "" }, "import"))).toEqual({ "entry.new": "" });
  });
});
