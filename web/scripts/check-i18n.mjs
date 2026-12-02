// Checks the app's translations (src/locales): every language has the keys
// en.json has, and no others; every message parses as ICU MessageFormat;
// and a translation uses the same {placeholders} as the English. Keys the
// code no longer uses are reported too. Exits non-zero on a problem, so
// `npm run check` fails.
//
// Usage: node scripts/check-i18n.mjs [file.json ...]   (default: src/locales/*)
// An instance's own SPECOLA_LOCALES_DIR files can be checked the same way;
// they may leave keys out (the built-in message is used), so for files
// given as arguments a missing key is only a warning.

import { readFileSync, readdirSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { parse, TYPE } from "@formatjs/icu-messageformat-parser";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const dir = join(root, "src/locales");
const en = JSON.parse(readFileSync(join(dir, "en.json"), "utf8"));
const args = process.argv.slice(2);
const files = args.length ? args : readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "en.json").map((f) => join(dir, f));

let errors = 0;
const err = (m) => (errors++, console.error("✗ " + m));
const warn = (m) => console.warn("! " + m);

// The placeholders a message uses: {name}, {n, plural, …} and those inside.
function args_(ast, out = new Set()) {
  for (const el of ast) {
    if (el.type === TYPE.argument || el.type === TYPE.number || el.type === TYPE.date || el.type === TYPE.time) out.add(el.value);
    if (el.type === TYPE.plural || el.type === TYPE.select) {
      out.add(el.value);
      for (const o of Object.values(el.options)) args_(o.value, out);
    }
    if (el.type === TYPE.tag) args_(el.children, out);
  }
  return out;
}

function placeholders(file, key, msg) {
  try {
    return args_(parse(msg, { ignoreTag: true }));
  } catch (e) {
    err(`${file}: ${key}: not valid ICU MessageFormat: ${e.message}`);
    return null;
  }
}

const enArgs = {};
for (const [k, v] of Object.entries(en)) enArgs[k] = placeholders("en.json", k, v);

for (const f of files) {
  const name = basename(f);
  let m;
  try {
    m = JSON.parse(readFileSync(f, "utf8"));
  } catch (e) {
    err(`${name}: not JSON: ${e.message}`);
    continue;
  }
  const missing = Object.keys(en).filter((k) => !(k in m));
  if (missing.length) (args.length ? warn : err)(`${name}: ${missing.length} keys missing: ${missing.slice(0, 12).join(", ")}${missing.length > 12 ? "…" : ""}`);
  for (const [k, v] of Object.entries(m)) {
    if (!(k in en)) {
      err(`${name}: ${k}: not a key of en.json`);
      continue;
    }
    if (typeof v !== "string") {
      err(`${name}: ${k}: not a string`);
      continue;
    }
    const a = placeholders(name, k, v);
    const b = enArgs[k];
    if (a && b) {
      const extra = [...a].filter((x) => !b.has(x));
      const lost = [...b].filter((x) => !a.has(x));
      if (extra.length) err(`${name}: ${k}: placeholders English doesn't have: ${extra.join(", ")}`);
      if (lost.length) warn(`${name}: ${k}: doesn't use ${lost.join(", ")}`);
    }
  }
}

// Keys nothing uses any more (only for the built-in files).
if (!args.length) {
  const src = [];
  const walk = (d) => {
    for (const e of readdirSync(d, { withFileTypes: true })) {
      const p = join(d, e.name);
      if (e.isDirectory()) walk(p);
      else if (/\.(svelte|ts)$/.test(e.name)) src.push(readFileSync(p, "utf8"));
    }
  };
  walk(join(root, "src"));
  const all = src.join("\n");
  const unused = Object.keys(en).filter((k) => !all.includes(`"${k}"`));
  if (unused.length) warn(`en.json: ${unused.length} keys the code doesn't name: ${unused.join(", ")}`);
}

if (errors) {
  console.error(`\n${errors} problem${errors === 1 ? "" : "s"} in the translations.`);
  process.exit(1);
}
console.log(`Translations: ${files.length + 1} languages, ${Object.keys(en).length} messages, all good.`);
