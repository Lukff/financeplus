// Generates src/lib/design/tokens.css from tokens.json (the design system's single input).
// Run with `task design:tokens`. Never edit tokens.css by hand.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const dir = resolve(dirname(fileURLToPath(import.meta.url)), "../src/lib/design");
const tokens = JSON.parse(readFileSync(resolve(dir, "tokens.json"), "utf8"));

const ref = (v) => v.replace(/\{([\w-]+)\}/g, "var(--$1)");

const shared = [];
const light = [];
const dark = [];

for (const t of tokens.color.tokens) {
  if (typeof t.value === "string") {
    shared.push(`--${t.name}: ${ref(t.value)};`);
  } else {
    light.push(`--${t.name}: ${t.value.light};`);
    dark.push(`--${t.name}: ${t.value.dark};`);
  }
}

for (const group of ["spacing", "radius", "size", "duration", "easing", "zIndex"]) {
  for (const t of tokens[group].tokens) shared.push(`--${t.name}: ${t.value};`);
}
for (const t of tokens.shadow.tokens) {
  light.push(`--${t.name}: ${t.value.light};`);
  dark.push(`--${t.name}: ${t.value.dark};`);
}
for (const [name, value] of Object.entries(tokens.type.families)) {
  shared.push(`--font-${name}: ${value};`);
}

const faces = tokens.type.fonts
  .map(
    (f) => `@font-face {
  font-family: "${f.family}";
  src: url("./${f.file}") format("woff2");
  font-weight: ${f.weight};
  font-style: ${f.style};
  font-display: swap;
}`,
  )
  .join("\n");

const block = (selector, lines, indent = "") =>
  `${indent}${selector} {\n${lines.map((l) => `${indent}  ${l}`).join("\n")}\n${indent}}`;

// Text sizes go out in rem, so the text size of the computer scales them (spacing stays in px).
const rem = (px) => `${parseFloat(px) / 16}rem`;

// One utility class per text style (text-title-2, text-amount, ...).
const textClasses = tokens.type.groups
  .flatMap((g) => g.styles.map((s) => ({ ...s, family: s.family ?? g.family })))
  .map((s) =>
    block(`.${s.name}`, [
      `font-family: var(--font-${s.family});`,
      `font-size: ${rem(s.fontSize)};`,
      `line-height: ${rem(s.lineHeight)};`,
      `font-weight: ${s.fontWeight};`,
      ...(s.letterSpacing ? [`letter-spacing: ${s.letterSpacing};`] : []),
    ]),
  )
  .join("\n\n");

const css = `/* Generated from tokens.json by scripts/design-tokens.mjs. Do not edit by hand. */
${faces}

${block(":root", ["color-scheme: light;", ...shared, ...light])}

${block('[data-theme="dark"]', ["color-scheme: dark;", ...dark])}

/* Before JS sets data-theme, follow the OS. */
@media (prefers-color-scheme: dark) {
${block(":root:not([data-theme])", ["color-scheme: dark;", ...dark], "  ")}
}

${textClasses}
`;

writeFileSync(resolve(dir, "tokens.css"), css);
console.log(`tokens.css written (${shared.length + light.length} tokens)`);
