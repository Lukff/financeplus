// Screens compose, components style. A file under screens/ must not hand-build an amount, a badge,
// a dialog shell or an account row with the Pomar classes; it uses Amount, Badge, Dialog and ListRow/AccountRow instead.

import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { describe, expect, it } from "vitest";

const screensDir = join(__dirname, "..", "screens");
const forbidden = /\bfp-(?:(?:amount|badge|acc)(?![\w])|(?:scrim|dialog(?:-title)?)(?![\w-]))/;

/** Files that may still use the classes, with the most hits allowed and why. Keep it short. */
const allowlist: Record<string, { max: number; reason: string }> = {
  "accounts/AccountRow.svelte": { max: 1, reason: "CSS selector that reaches the Amount inside the row" },
  "Accounts.svelte": { max: 1, reason: "group header row (fp-acc-group), not a data row" },
  "DevComponents.svelte": { max: 1, reason: "component gallery shows the raw class next to the atom" },
  "Home.svelte": { max: 2, reason: "net-worth account list: link row with fp-acc, not a ListRow" },
  "ImportFlow.svelte": {
    max: 3,
    reason: "amount tones (fn strings), signed amounts without symbol in grid and summary",
  },
  "ReconcileDialog.svelte": { max: 1, reason: "candidate amount without symbol and with sign" },
  "Register.svelte": {
    max: 1,
    reason: "register grid cells: signed amounts without symbol, tone from amountToneClass",
  },
  "ReportsCashFlow.svelte": {
    max: 2,
    reason: "dashed badge modifier on top of the warning tone; signed amount (sign:true)",
  },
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
  it("no screen builds fp-amount, fp-badge, fp-acc, fp-scrim or fp-dialog by hand beyond the allowlist", () => {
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

// Freeze the layout debt. Per file, three numbers may only go down (the baseline in
// design-guard.baseline.json holds today's values and must equal the file, so an improvement lowers it):
// - styleLines: lines of <style> in a screen (screens own layout CSS);
// - shared: re-declarations of the layout names every screen used to copy (.screen, .list, .center, .head,
//   .actions, .form) in a screen's <style>;
// - raw: declarations in screens and components whose color, background, font-size, font-weight,
//   border-radius, gap, padding or margin is not a token (var(--…)), 0 or a keyword.
// A file without a baseline entry gets NEW_FILE. After lowering the numbers on purpose, rewrite the baseline:
//   GUARD_WRITE=1 pnpm exec vitest run src/lib/design-guard.test.ts

const libComponentsDir = join(__dirname, "components");
const baselinePath = join(__dirname, "design-guard.baseline.json");
type Metrics = { styleLines: number; shared: number; raw: number };
/** Budget of a file that is not in the baseline: a new screen composes components and may keep a small grid. */
const NEW_FILE: Metrics = { styleLines: 30, shared: 0, raw: 0 };

const sharedName = /\.(?:screen|list|center|head|actions|form)(?![\w-])/g;
const tokenProps =
  /^\s*(color|background(?:-color)?|font-size|font-weight|border-radius|gap|row-gap|column-gap|padding(?:-[a-z]+)?|margin(?:-[a-z]+)?)\s*:\s*([^;]+);?/;
const rawLength = /(?:^|[^\w.-])-?\d*\.?\d+(?:px|rem|em)\b/;
const rawColor = /#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|oklch)\(/;

function styleBlocks(src: string): string[] {
  return [...src.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1]);
}

function stripVars(value: string): string {
  let v = value;
  for (let i = 0; i < 5 && v.includes("var("); i++) v = v.replace(/var\([^()]*\)/g, "");
  return v;
}

/** One declaration line is raw when its value, without the tokens, still has a length, a colour or a numeric weight. */
function isRaw(line: string): boolean {
  const m = tokenProps.exec(line);
  if (!m) return false;
  const value = stripVars(m[2]);
  if (m[1] === "font-weight") return /\b\d{3}\b/.test(value);
  return rawLength.test(value) || rawColor.test(value);
}

function measure(file: string, isScreen: boolean): Metrics {
  const blocks = styleBlocks(readFileSync(file, "utf8"));
  const lines = blocks.flatMap((b) => b.split("\n").filter((l) => l.trim() !== ""));
  return {
    styleLines: isScreen ? lines.length : 0,
    shared: isScreen ? blocks.reduce((n, b) => n + (b.match(sharedName)?.length ?? 0), 0) : 0,
    raw: lines.filter(isRaw).length,
  };
}

function currentMetrics(): Record<string, Metrics> {
  const out: Record<string, Metrics> = {};
  for (const [dir, prefix, isScreen] of [
    [screensDir, "screens/", true],
    [libComponentsDir, "lib/components/", false],
  ] as const) {
    for (const file of svelteFiles(dir)) {
      const m = measure(file, isScreen);
      if (m.styleLines || m.shared || m.raw) out[prefix + relative(dir, file).split(sep).join("/")] = m;
    }
  }
  return Object.fromEntries(Object.entries(out).sort(([a], [b]) => a.localeCompare(b)));
}

describe("design guard: layout debt only goes down", () => {
  const current = currentMetrics();
  if (process.env.GUARD_WRITE) writeFileSync(baselinePath, JSON.stringify(current, null, 2) + "\n");
  const baseline: Record<string, Metrics> = JSON.parse(readFileSync(baselinePath, "utf8"));

  it("no file grows its <style>, re-declares shared layout names or adds raw values", () => {
    const problems: string[] = [];
    for (const [rel, m] of Object.entries(current)) {
      const max = baseline[rel] ?? NEW_FILE;
      for (const k of ["styleLines", "shared", "raw"] as const) {
        if (m[k] > max[k]) problems.push(`${rel}: ${k} ${m[k]} > ${max[k]}`);
      }
    }
    expect(
      problems,
      `use a component, a token (var(--…)) or a text-* type class instead of local CSS (docs/backlog.md):\n${problems.join("\n")}`,
    ).toEqual([]);
  });

  it("the baseline matches the files (lower it after an improvement)", () => {
    const stale = Object.entries(baseline).flatMap(([rel, max]) => {
      const m = current[rel] ?? { styleLines: 0, shared: 0, raw: 0 };
      return m.styleLines < max.styleLines || m.shared < max.shared || m.raw < max.raw
        ? [`${rel}: ${JSON.stringify(m)} < ${JSON.stringify(max)}`]
        : [];
    });
    expect(stale, `rewrite the baseline with GUARD_WRITE=1:\n${stale.join("\n")}`).toEqual([]);
  });
});

// DevComponents is the catalog. Every component in lib/components is shown there, except the ones
// below; the list only shrinks (an entry that is now shown fails the second test).
const notInCatalog: Record<string, string> = {
  "CardDaysFields.svelte": "not yet in the catalog",
  "ForecastActions.svelte": "not yet in the catalog",
  "InstallmentFields.svelte": "not yet in the catalog",
  "LedgerMenu.svelte": "app shell: needs a session; seen in the sidebar",
  "Menu.svelte": "not yet in the catalog",
  "MoneyInput.svelte": "not yet in the catalog",
  "OpeningDirection.svelte": "not yet in the catalog",
  "PageTabs.svelte": "not yet in the catalog",
  "PasswordField.svelte": "not yet in the catalog",
  "PayeeField.svelte": "not yet in the catalog",
  "ReportFilterBar.svelte": "not yet in the catalog",
  "Select.svelte": "not yet in the catalog",
  "ShortcutsDialog.svelte": "app shell: global shortcuts dialog",
  "Sidebar.svelte": "app shell: the sidebar itself",
  "SidebarItem.svelte": "not yet in the catalog",
  "TagChip.svelte": "not yet in the catalog",
  "TagPicker.svelte": "not yet in the catalog",
  "ToastHost.svelte": "app shell: the toast layer",
};

describe("design guard: DevComponents is the catalog", () => {
  const catalog = ["DevComponents.svelte", "DevCharts.svelte"]
    .map((f) => readFileSync(join(screensDir, f), "utf8"))
    .join("\n");
  const components = readdirSync(libComponentsDir).filter((f) => f.endsWith(".svelte"));
  const shown = (f: string) => catalog.includes(`$lib/components/${f}"`);

  it("every component is shown in DevComponents", () => {
    const missing = components.filter((f) => !shown(f) && !(f in notInCatalog));
    expect(missing, "add it to DevComponents").toEqual([]);
  });

  it("every catalog exception is still needed", () => {
    const done = Object.keys(notInCatalog).filter((f) => !components.includes(f) || shown(f));
    expect(done, "remove from notInCatalog").toEqual([]);
  });
});

describe("design guard: colours and numbers come from the system", () => {
  const files = [...svelteFiles(screensDir), ...svelteFiles(join(__dirname, "components"))];

  it("no screen or component writes a hex colour in its <style> (tokens only)", () => {
    const problems = files.flatMap((file) => {
      const style =
        readFileSync(file, "utf8")
          .match(/<style[\s\S]*?<\/style>/g)
          ?.join("\n") ?? "";
      return /#[0-9a-fA-F]{3,8}\b/.test(style) ? [relative(screensDir, file)] : [];
    });
    expect(problems).toEqual([]);
  });

  it("no screen builds its own Intl.NumberFormat (formatCount and formatBRL in $lib/format)", () => {
    const problems = svelteFiles(screensDir).filter((file) =>
      readFileSync(file, "utf8").includes("new Intl.NumberFormat"),
    );
    expect(problems.map((f) => relative(screensDir, f))).toEqual([]);
  });
});

// A class that no stylesheet defines renders as plain text, and nothing else reports it. A component's
// scoped <style> only counts for its own file, unless the selector is :global.
describe("design guard: classes exist", () => {
  const sourceRoot = __dirname + "/..";
  const classes = (css: string) =>
    [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/\.(fp-[\w-]+)/g)].map((m) => m[1]);
  const files = svelteFiles(sourceRoot).map((path) => ({ path, src: readFileSync(path, "utf8") }));
  const global = [
    ...readdirSync(sourceRoot, { recursive: true, encoding: "utf8" })
      .filter((f) => f.endsWith(".css"))
      .flatMap((f) => classes(readFileSync(join(sourceRoot, f), "utf8"))),
    ...files.flatMap((f) =>
      styleBlocks(f.src).flatMap((b) => [...b.matchAll(/:global\(([^)]*)\)/g)].flatMap((m) => classes(m[1]))),
    ),
  ];

  it("every fp-* class in markup is defined in a stylesheet", () => {
    const problems = files.flatMap(({ path, src }) => {
      const defined = new Set([...global, ...styleBlocks(src).flatMap(classes)]);
      const markup = src.replace(/<style[^>]*>[\s\S]*?<\/style>|<!--[\s\S]*?-->/g, "");
      const used = markup.matchAll(/(?<![\w.#/-])fp-[a-z0-9]+(?:(?:-|--|__)[a-z0-9]+)*(?![\w-])/g);
      return [...used].filter((m) => !defined.has(m[0])).map((m) => `${relative(sourceRoot, path)}: ${m[0]}`);
    });
    expect(problems).toEqual([]);
  });
});

// A selector or a panel built by hand takes the system's look or misses the shared keyboard handling.
describe("design guard: selectors and panels come from components", () => {
  const sourceRoot = __dirname + "/..";
  const using = (tag: RegExp) =>
    svelteFiles(sourceRoot)
      .filter((f) => tag.test(readFileSync(f, "utf8").replace(/<!--[\s\S]*?-->|\/\/.*$/gm, "")))
      .map((f) => relative(sourceRoot, f).split(sep).join("/"))
      .sort();

  it("only Select writes a <select>", () => {
    expect(using(/<select[\s>]/)).toEqual(["lib/components/Select.svelte"]);
  });

  it("a <details> is a Popover or a listed disclosure", () => {
    expect(using(/<details[\s>]/)).toEqual([
      "lib/components/Popover.svelte",
      "lib/components/ReportFilterBar.svelte", // saved filters: a panel with its own dialogs
      "screens/QuickEntryDialog.svelte", // "Mais opções" disclosure
    ]);
  });
});
