// UX2-S5: screens compose, components style. A file under screens/ must not hand-build an amount, a badge
// or an account row with the Pomar classes; it uses Amount, Badge and ListRow/AccountRow instead.

import { readdirSync, readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { describe, expect, it } from "vitest";

const screensDir = join(__dirname, "..", "screens");
const forbidden = /\bfp-(?:amount|badge|acc)(?![\w])/;

/** Files that may still use the classes, with the most hits allowed and why. Keep it short. */
const allowlist: Record<string, { max: number; reason: string }> = {
  "accounts/AccountRow.svelte": { max: 1, reason: "CSS selector that reaches the Amount inside the row" },
  "Accounts.svelte": { max: 1, reason: "group header row (fp-acc-group), not a data row" },
  "DevComponents.svelte": { max: 1, reason: "component gallery shows the raw class next to the atom" },
  "Home.svelte": { max: 2, reason: "net-worth account list: link row with fp-acc, not a ListRow" },
  "home/HomeBudgetCard.svelte": { max: 3, reason: "badges are <li> items of a counts list" },
  "ImportFlow.svelte": { max: 4, reason: "amount tones (fn strings), signed amounts without symbol in grid and summary" },
  "ReconcileDialog.svelte": { max: 1, reason: "candidate amount without symbol and with sign" },
  "Register.svelte": { max: 2, reason: "register grid cells: signed amounts without symbol, tone from amountToneClass" },
  "ReportsCashFlow.svelte": { max: 2, reason: "dashed badge modifier on top of the warning tone; signed amount (sign:true)" },
  "RuleDialog.svelte": { max: 1, reason: "preview amount without symbol, with sign" },
  "RulesApplyDialog.svelte": { max: 1, reason: "preview amount without symbol, with sign" },
  "TransactionDetailsDialog.svelte": { max: 1, reason: "split amount without symbol" },
};

function svelteFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? svelteFiles(join(dir, e.name)) : e.name.endsWith(".svelte") ? [join(dir, e.name)] : [],
  );
}

/** Hits as "file:line token", with <style> blocks blanked (keeping line numbers). */
function hits(file: string): string[] {
  const src = readFileSync(file, "utf8").replace(/<style[\s\S]*?<\/style>/g, (s) => s.replace(/[^\n]/g, " "));
  return src.split("\n").flatMap((line, i) => (forbidden.test(line) ? [`${i + 1} ${line.trim().slice(0, 70)}`] : []));
}

describe("design guard: screens compose, components style", () => {
  it("no screen builds fp-amount, fp-badge or fp-acc by hand beyond the allowlist", () => {
    const problems: string[] = [];
    for (const file of svelteFiles(screensDir)) {
      const rel = relative(screensDir, file).split(sep).join("/");
      const found = hits(file);
      const max = allowlist[rel]?.max ?? 0;
      if (found.length > max) {
        problems.push(...found.map((h) => `${rel}:${h}`));
      }
    }
    expect(problems, `use Amount, Badge or ListRow instead:\n${problems.join("\n")}`).toEqual([]);
  });

  it("every allowlist entry is still needed", () => {
    for (const [rel, { max }] of Object.entries(allowlist)) {
      if (max === 0) continue;
      const n = hits(join(screensDir, rel)).length;
      expect(n, `${rel}: allowlist allows ${max}, file has ${n}; lower it`).toBe(max);
    }
  });
});
