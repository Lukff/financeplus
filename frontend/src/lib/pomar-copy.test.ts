import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

// docs/design-system is the Pomar's source; the app imports its own copy of the CSS and tokens,
// so the two must never drift apart.
const repo = resolve(process.cwd(), "..");
const read = (path: string) => readFileSync(resolve(repo, path), "utf8").replace(/\r\n/g, "\n");

describe("the vendored design system matches docs/design-system", () => {
  it.each([
    ["docs/design-system/components/bundle.css", "frontend/src/lib/design/bundle.css"],
    ["docs/design-system/tokens.json", "frontend/src/lib/design/tokens.json"],
  ])("%s", (source, copy) => {
    expect(read(copy)).toBe(read(source));
  });
});
