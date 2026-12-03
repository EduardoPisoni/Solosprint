#!/usr/bin/env node
// Generates apps/web/src/styles/tokens.css from design/tokens.json.
//
//   node scripts/build-tokens.mjs           write the file
//   node scripts/build-tokens.mjs --check   exit 1 if the file is out of date
//
// design/tokens.json is the single source of truth. The output has:
//   - raw CSS variables (--surface, --space-4, ...) for the light theme on
//     :root, the dark theme under prefers-color-scheme and [data-theme="dark"]
//   - a Tailwind v4 @theme that maps them to utilities (bg-surface,
//     text-ink, rounded-md, text-body, font-display, ...)
//
// Font families point at next/font variables (--nf-display, --nf-sans,
// --nf-mono) when present, falling back to the family names in the tokens.

import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const root = new URL("../", import.meta.url);
const SOURCE = new URL("design/tokens.json", root);
const OUTPUT = new URL("apps/web/src/styles/tokens.css", root);

const tokens = JSON.parse(readFileSync(SOURCE, "utf8"));
const themes = tokens.color.themes.map((t) => t.id);
const [primaryTheme] = themes;

function colorValue(token, theme) {
  const v = token.value;
  if (typeof v === "string") return theme === primaryTheme ? v : null;
  return v[theme] ?? null;
}

function colorVars(theme, indent) {
  return tokens.color.tokens
    .map((t) => [t.name, colorValue(t, theme)])
    .filter(([, v]) => v !== null)
    .map(([name, v]) => `${indent}--${name}: ${v};`)
    .join("\n");
}

function scaleVars(family, indent) {
  return (tokens[family]?.tokens ?? [])
    .map((t) => `${indent}--${t.name}: ${t.value};`)
    .join("\n");
}

// "\"Space Grotesk\", ui-sans-serif, sans-serif"
//   -> "var(--nf-display, \"Space Grotesk\"), ui-sans-serif, sans-serif"
function fontStack(key, stack) {
  const [first, ...rest] = stack.split(",").map((s) => s.trim());
  return [`var(--nf-${key}, ${first})`, ...rest].join(", ");
}

const dark = themes.find((t) => t === "dark");

const lines = [
  `/* ${tokens.name} — generated from design/tokens.json by scripts/build-tokens.mjs. Do not edit. */`,
  "",
  ":root {",
  "  color-scheme: light;",
  colorVars(primaryTheme, "  "),
  scaleVars("spacing", "  "),
  "}",
];

if (dark) {
  lines.push(
    "",
    "@media (prefers-color-scheme: dark) {",
    '  :root:not([data-theme="light"]) {',
    "    color-scheme: dark;",
    colorVars(dark, "    "),
    "  }",
    "}",
    "",
    ':root[data-theme="dark"] {',
    "  color-scheme: dark;",
    colorVars(dark, "  "),
    "}",
  );
}

lines.push(
  "",
  "/* Tailwind utilities: bg-surface, text-ink, border-line, bg-brand, ... */",
  "@theme inline {",
  ...tokens.color.tokens.map((t) => `  --color-${t.name}: var(--${t.name});`),
  "}",
  "",
  "/* static: emit every variable, so plain CSS can use var(--font-sans) etc. */",
  "@theme static {",
  ...Object.entries(tokens.type.families).map(
    ([key, stack]) => `  --font-${key}: ${fontStack(key, stack)};`,
  ),
  "",
  ...(tokens.radius?.tokens ?? []).map((t) => `  --${t.name}: ${t.value};`),
  "",
  ...tokens.type.groups.flatMap((group) =>
    group.styles.flatMap((s) => [
      `  --text-${s.name}: ${s.fontSize};`,
      `  --text-${s.name}--line-height: ${s.lineHeight};`,
      `  --text-${s.name}--font-weight: ${s.fontWeight};`,
    ]),
  ),
  "}",
  "",
);

const css = lines.join("\n");
const outPath = fileURLToPath(OUTPUT);

if (process.argv.includes("--check")) {
  let current = "";
  try {
    current = readFileSync(OUTPUT, "utf8");
  } catch {
    // missing file counts as out of date
  }
  if (current !== css) {
    console.error(
      `${outPath} is out of date. Run "node scripts/build-tokens.mjs" and commit the result.`,
    );
    process.exit(1);
  }
  console.log("tokens.css is up to date");
} else {
  writeFileSync(OUTPUT, css);
  console.log(`wrote ${outPath}`);
}
