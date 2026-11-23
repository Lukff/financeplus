// Derives and checks the tag palette (tag-N, tag-N-bg, tag-N-ink; light and dark).
//   node scripts/tag-palette-check.mjs           report only (exit 1 when a threshold fails)
//   node scripts/tag-palette-check.mjs --write   also rewrites the tag-N* values in tokens.json
// The light fills are the decided input; everything else is derived. No dependencies.
// Thresholds: fill >= 3:1 on surface, chip ink >= 4.5:1 on bg, CIEDE2000 >= 10 between any two
// slots and between each slot and `negative`, in both themes.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const file = resolve(dirname(fileURLToPath(import.meta.url)), "../src/lib/design/tokens.json");
const LIGHT_FILLS = process.env.FILLS
  ? JSON.parse(process.env.FILLS)
  : ["#2a78d6", "#e8612c", "#1b9a6c", "#d4558c", "#b07d00", "#0089a3", "#8a5a2b", "#a23c9b"];
const MIN_FILL = 3,
  MIN_CHIP = 4.5,
  MIN_DELTA = 10;

const hex2rgb = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
const rgb2hex = (c) =>
  "#" +
  c
    .map((v) =>
      Math.round(Math.min(1, Math.max(0, v)) * 255)
        .toString(16)
        .padStart(2, "0"),
    )
    .join("");
const lin = (v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
const delin = (v) => (v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055);
const lum = (h) => {
  const [r, g, b] = hex2rgb(h).map(lin);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a, b) => {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
};

function toOklch(h) {
  const [r, g, b] = hex2rgb(h).map(lin);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return [L, Math.hypot(A, B), Math.atan2(B, A)];
}
function fromOklch(L, C, H) {
  // Reduce chroma until the colour fits in sRGB.
  for (let c = C; c >= 0; c -= 0.002) {
    const A = c * Math.cos(H),
      B = c * Math.sin(H);
    const l = (L + 0.3963377774 * A + 0.2158037573 * B) ** 3;
    const m = (L - 0.1055613458 * A - 0.0638541728 * B) ** 3;
    const s = (L - 0.0894841775 * A - 1.291485548 * B) ** 3;
    const rgb = [
      4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
      -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
      -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
    ];
    if (rgb.every((v) => v >= -0.0005 && v <= 1.0005)) return rgb2hex(rgb.map(delin));
  }
  return rgb2hex([L, L, L].map(delin));
}

function lab(h) {
  const [r, g, b] = hex2rgb(h).map(lin);
  const xyz = [
    (0.4124564 * r + 0.3575761 * g + 0.1804375 * b) / 0.95047,
    0.2126729 * r + 0.7151522 * g + 0.072175 * b,
    (0.0193339 * r + 0.119192 * g + 0.9503041 * b) / 1.08883,
  ].map((t) => (t > 216 / 24389 ? Math.cbrt(t) : ((24389 / 27) * t + 16) / 116));
  return [116 * xyz[1] - 16, 500 * (xyz[0] - xyz[1]), 200 * (xyz[1] - xyz[2])];
}
function de2000(h1, h2) {
  const [L1, a1, b1] = lab(h1),
    [L2, a2, b2] = lab(h2);
  const rad = Math.PI / 180,
    deg = 180 / Math.PI;
  const C1 = Math.hypot(a1, b1),
    C2 = Math.hypot(a2, b2),
    Cm = (C1 + C2) / 2;
  const G = 0.5 * (1 - Math.sqrt(Cm ** 7 / (Cm ** 7 + 25 ** 7)));
  const ap1 = (1 + G) * a1,
    ap2 = (1 + G) * a2;
  const Cp1 = Math.hypot(ap1, b1),
    Cp2 = Math.hypot(ap2, b2);
  const hp = (b, a) => (b === 0 && a === 0 ? 0 : (Math.atan2(b, a) * deg + 360) % 360);
  const hp1 = hp(b1, ap1),
    hp2 = hp(b2, ap2);
  const dL = L2 - L1,
    dC = Cp2 - Cp1;
  let dh = 0;
  if (Cp1 * Cp2 !== 0) {
    dh = hp2 - hp1;
    if (dh > 180) dh -= 360;
    else if (dh < -180) dh += 360;
  }
  const dH = 2 * Math.sqrt(Cp1 * Cp2) * Math.sin((dh * rad) / 2);
  const Lm = (L1 + L2) / 2,
    Cpm = (Cp1 + Cp2) / 2;
  let hm = hp1 + hp2;
  if (Cp1 * Cp2 !== 0) hm = Math.abs(hp1 - hp2) <= 180 ? hm / 2 : hp1 + hp2 < 360 ? (hm + 360) / 2 : (hm - 360) / 2;
  const T =
    1 -
    0.17 * Math.cos((hm - 30) * rad) +
    0.24 * Math.cos(2 * hm * rad) +
    0.32 * Math.cos((3 * hm + 6) * rad) -
    0.2 * Math.cos((4 * hm - 63) * rad);
  const Sl = 1 + (0.015 * (Lm - 50) ** 2) / Math.sqrt(20 + (Lm - 50) ** 2);
  const Sc = 1 + 0.045 * Cpm,
    Sh = 1 + 0.015 * Cpm * T;
  const Rt = -2 * Math.sqrt(Cpm ** 7 / (Cpm ** 7 + 25 ** 7)) * Math.sin(60 * Math.exp(-(((hm - 275) / 25) ** 2)) * rad);
  return Math.sqrt((dL / Sl) ** 2 + (dC / Sc) ** 2 + (dH / Sh) ** 2 + Rt * (dC / Sc) * (dH / Sh));
}

const doc = JSON.parse(readFileSync(file, "utf8"));
const tok = (n) => doc.color.tokens.find((t) => t.name === n).value;
const surface = { light: tok("surface").light, dark: tok("surface").dark };
const negative = { light: tok("negative").light, dark: tok("negative").dark };

function derive(lightFill) {
  const [L, C, H] = toOklch(lightFill);
  // Dark fill: keep the hue; raise lightness until 3:1 on the dark surface.
  let dl = L,
    darkFill = lightFill;
  while (contrast(darkFill, surface.dark) < MIN_FILL && dl < 1) {
    dl += 0.005;
    darkFill = fromOklch(dl, C, H);
  }
  // Chips: soft tint of the hue as background, ink of the same hue pushed until >= 6:1 (floor 4.5).
  const lightBg = fromOklch(0.955, Math.min(C * 0.28, 0.05), H);
  let il = 0.5,
    lightInk = fromOklch(il, C * 0.8, H);
  while (contrast(lightInk, lightBg) < 6 && il > 0.1) {
    il -= 0.005;
    lightInk = fromOklch(il, C * 0.8, H);
  }
  const darkBg = fromOklch(0.28, Math.min(C * 0.3, 0.05), H);
  let dil = 0.8,
    darkInk = fromOklch(dil, C * 0.5, H);
  while (contrast(darkInk, darkBg) < 6 && dil < 0.98) {
    dil += 0.005;
    darkInk = fromOklch(dil, C * 0.5, H);
  }
  return { light: { fill: lightFill, bg: lightBg, ink: lightInk }, dark: { fill: darkFill, bg: darkBg, ink: darkInk } };
}
const slots = LIGHT_FILLS.map(derive);

let fail = false;
const check = (ok, msg) => {
  if (!ok) {
    fail = true;
    console.log("  FAIL " + msg);
  }
};
let minFill = 99,
  minChip = 99,
  minPair = 99,
  minNeg = 99;
for (const theme of ["light", "dark"]) {
  console.log(`\n[${theme}] surface ${surface[theme]}, negative ${negative[theme]}`);
  slots.forEach((s, i) => {
    const v = s[theme];
    const f = contrast(v.fill, surface[theme]),
      c = contrast(v.ink, v.bg),
      cs = contrast(v.ink, surface[theme]);
    const dn = de2000(v.fill, negative[theme]);
    minFill = Math.min(minFill, f);
    minChip = Math.min(minChip, c, cs);
    minNeg = Math.min(minNeg, dn);
    console.log(
      `  tag-${i + 1} fill ${v.fill} (${f.toFixed(2)}:1)  bg ${v.bg}  ink ${v.ink} (${c.toFixed(2)}:1 on bg, ${cs.toFixed(2)}:1 on surface)  dE-negative ${dn.toFixed(1)}`,
    );
    check(f >= MIN_FILL, `tag-${i + 1} ${theme} fill ${f.toFixed(2)} < ${MIN_FILL}`);
    check(c >= MIN_CHIP && cs >= MIN_CHIP, `tag-${i + 1} ${theme} chip < ${MIN_CHIP}`);
    check(dn >= MIN_DELTA, `tag-${i + 1} ${theme} too close to negative (${dn.toFixed(1)})`);
  });
  for (let i = 0; i < 8; i++)
    for (let j = i + 1; j < 8; j++) {
      const d = de2000(slots[i][theme].fill, slots[j][theme].fill);
      minPair = Math.min(minPair, d);
      check(d >= MIN_DELTA, `tag-${i + 1}/tag-${j + 1} ${theme} distance ${d.toFixed(1)}`);
    }
}
// Pomar ("Visualização de dados"): each pair of neighbouring slots passes ΔE ≥ 19 in normal vision
// and ΔE ≥ 8.4 under colour-vision deficiency. Machado et al. (2009) full-severity matrices, in
// linear RGB.
const CVD = {
  protan: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  deutan: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  tritan: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
};
const simulate = (h, m) => {
  const c = hex2rgb(h).map(lin);
  return rgb2hex(m.map((r) => delin(Math.min(1, Math.max(0, r[0] * c[0] + r[1] * c[1] + r[2] * c[2])))));
};
const MIN_NEIGHBOUR = 19,
  MIN_NEIGHBOUR_CVD = 8.4;
let minNb = 99,
  minNbCvd = 99;
for (const theme of ["light", "dark"]) {
  for (let i = 0; i < 7; i++) {
    const a = slots[i][theme].fill,
      b = slots[i + 1][theme].fill;
    const d = de2000(a, b);
    minNb = Math.min(minNb, d);
    check(
      d >= MIN_NEIGHBOUR,
      `neighbours tag-${i + 1}/tag-${i + 2} ${theme} normal-vision distance ${d.toFixed(1)} < ${MIN_NEIGHBOUR}`,
    );
    for (const [kind, m] of Object.entries(CVD)) {
      const dc = de2000(simulate(a, m), simulate(b, m));
      minNbCvd = Math.min(minNbCvd, dc);
      check(
        dc >= MIN_NEIGHBOUR_CVD,
        `neighbours tag-${i + 1}/tag-${i + 2} ${theme} ${kind} distance ${dc.toFixed(1)} < ${MIN_NEIGHBOUR_CVD}`,
      );
    }
  }
}
console.log(
  `\nNeighbours: min normal-vision dE ${minNb.toFixed(1)} (threshold ${MIN_NEIGHBOUR}), min colour-deficient dE ${minNbCvd.toFixed(1)} (threshold ${MIN_NEIGHBOUR_CVD})`,
);
console.log(
  `\nSummary: min fill contrast ${minFill.toFixed(2)}, min chip contrast ${minChip.toFixed(2)}, min slot-slot dE ${minPair.toFixed(1)}, min slot-negative dE ${minNeg.toFixed(1)} (thresholds ${MIN_FILL} / ${MIN_CHIP} / ${MIN_DELTA})`,
);

if (process.argv.includes("--write")) {
  // Rewrite only the value objects, keeping the one-token-per-line layout.
  let text = readFileSync(file, "utf8");
  slots.forEach((s, i) => {
    const n = i + 1;
    for (const [name, key] of [
      [`tag-${n}`, "fill"],
      [`tag-${n}-bg`, "bg"],
      [`tag-${n}-ink`, "ink"],
    ]) {
      text = text.replace(
        new RegExp(`("name": "${name}", "value": )\\{[^}]*\\}`),
        `$1{"light": "${s.light[key]}", "dark": "${s.dark[key]}"}`,
      );
    }
  });
  writeFileSync(file, text);
  console.log("tokens.json updated; run `task design:tokens` to regenerate tokens.css");
}
process.exit(fail ? 1 : 0);
