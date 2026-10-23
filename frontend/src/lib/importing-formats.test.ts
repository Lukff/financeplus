import { describe, expect, it } from "vitest";
import { acceptedExtensions, extensionsLabel, statementPattern } from "./importing";

const registered = [
  { extensions: ["csv"] },
  { extensions: ["pdf"] },
  { extensions: ["ofx", "qfx"] },
];

describe("accepted statement formats", () => {
  it("lists every extension once, in a stable display order, whatever the order of the sources", () => {
    expect(acceptedExtensions(registered)).toEqual(["ofx", "qfx", "csv", "pdf"]);
    expect(acceptedExtensions([...registered].reverse())).toEqual(["ofx", "qfx", "csv", "pdf"]);
  });

  it("normalizes case and a leading dot, drops repeats and puts unknown types last, alphabetically", () => {
    expect(acceptedExtensions([{ extensions: [".OFX", "ofx"] }, { extensions: ["xlsx", "cnab"] }, { extensions: ["csv"] }])).toEqual([
      "ofx",
      "csv",
      "cnab",
      "xlsx",
    ]);
  });

  it("tolerates a source with no extensions and an empty list", () => {
    expect(acceptedExtensions([{ extensions: null as unknown as string[] }])).toEqual([]);
    expect(acceptedExtensions([])).toEqual([]);
    expect(statementPattern([])).toBe("");
  });

  it("builds the picker pattern from the sources", () => {
    expect(statementPattern(registered)).toBe("*.ofx;*.qfx;*.csv;*.pdf");
    expect(statementPattern([{ extensions: ["csv"] }])).toBe("*.csv");
  });

  it("writes the accepted types as one pt-BR phrase", () => {
    expect(extensionsLabel(["ofx", "qfx", "csv", "pdf"])).toBe("OFX, QFX, CSV e PDF");
    expect(extensionsLabel(["ofx", "csv"])).toBe("OFX e CSV");
    expect(extensionsLabel(["pdf"])).toBe("PDF");
    expect(extensionsLabel([])).toBe("");
  });
});
