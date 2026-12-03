import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const messagesDir = join(__dirname, "..", "..", "messages");

function loadMessages(locale: string): Record<string, string> {
  const raw = JSON.parse(readFileSync(join(messagesDir, `${locale}.json`), "utf8")) as Record<string, string>;
  delete raw.$schema;
  return raw;
}

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{([a-zA-Z0-9_]+)\}/g)].map((m) => m[1]).sort();
}

describe("i18n message parity", () => {
  const pt = loadMessages("pt-BR");
  const en = loadMessages("en");

  it("has the exact same keys in pt-BR and en", () => {
    const ptKeys = Object.keys(pt);
    const enKeys = Object.keys(en);
    expect(enKeys.filter((k) => !(k in pt))).toEqual([]);
    expect(ptKeys.filter((k) => !(k in en))).toEqual([]);
  });

  // A text with a "_no_keyring" variant promises something only a password vault delivers.
  it("never calls directly a message that has a variant for computers without a vault", () => {
    const src = join(__dirname, "..");
    const guarded = Object.keys(pt)
      .filter((k) => k.endsWith("_no_keyring") && k.replace(/_no_keyring$/, "") in pt)
      .map((k) => k.replace(/_no_keyring$/, ""));
    const direct = readdirSync(src, { recursive: true, encoding: "utf8" })
      .filter((f) => f.endsWith(".svelte"))
      .flatMap((f) => {
        const text = readFileSync(join(src, f), "utf8");
        return guarded.filter((k) => text.includes(`m.${k}()`)).map((k) => `${f}: ${k}`);
      });
    expect(guarded.length).toBeGreaterThan(0);
    expect(direct).toEqual([]);
  });

  it("keeps identical placeholders and non-empty values for every key", () => {
    for (const [key, ptVal] of Object.entries(pt)) {
      const enVal = en[key];
      expect(ptVal.trim().length, `empty pt-BR value for ${key}`).toBeGreaterThan(0);
      expect(enVal.trim().length, `empty en value for ${key}`).toBeGreaterThan(0);
      expect(placeholders(enVal), `placeholder mismatch for ${key}`).toEqual(placeholders(ptVal));
    }
  });
});
