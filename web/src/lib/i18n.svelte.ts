// The app's translations. Messages are ICU MessageFormat strings, one JSON
// file per language in src/locales (en.json is the source: every key is
// there). An instance can add languages, or change some messages, without
// rebuilding: the server hands out the files of SPECOLA_LOCALES_DIR at
// /locales/{lang}.json (internal/server/locales.go), merged here over the
// built-in ones.
//
// t(key, values) is reactive: templates that call it render again when the
// language changes. Dates, numbers, lists and sizes go through Intl, in the
// app's language rather than the browser's.

import { IntlMessageFormat } from "intl-messageformat";
import en from "../locales/en.json";

export type MessageKey = keyof typeof en;
type Messages = Partial<Record<string, string>>;

// The built-in languages besides English, loaded when chosen.
const builtIn = import.meta.glob<{ default: Messages }>("../locales/*.json");
const builtInCodes = Object.keys(builtIn)
  .map((p) => p.replace(/^.*\/(.+)\.json$/, "$1"))
  .filter((c) => c !== "en");

/**
 * Development aids, not translations: en-XA is English accented and made a
 * third longer, to find text that doesn't fit or isn't translated; ar-XB is
 * English laid out right to left.
 */
const PSEUDO = ["en-XA", "ar-XB"];
const RTL = new Set(["ar", "he", "fa", "ur", "ps", "sd", "ug", "yi", "dv", "ckb"]);
const KEY = "specola:locale";

export const i18n = $state({
  /** The language in use, a BCP 47 tag. */
  locale: "en",
  dir: "ltr" as "ltr" | "rtl",
  /** The languages on offer: built in, added by the instance. */
  available: ["en", ...builtInCodes] as string[],
  /** Bumped when messages change, so t() is read again. */
  version: 0,
});

let messages: Messages = en;
// The languages SPECOLA_LOCALES_DIR has files for (internal/server/locales.go).
let serverLocales: string[] = [];
const formatters = new Map<string, IntlMessageFormat>();

export const isRTL = (code: string) => RTL.has(code.split("-")[0].toLowerCase()) || code === "ar-XB";

/** The message key in the current language, with values filled in. */
export function t(key: MessageKey, values?: Record<string, string | number | Date | boolean | null | undefined>): string {
  void i18n.version;
  const src = messages[key] ?? en[key] ?? key;
  if (!values && !src.includes("{") && !src.includes("'")) return src;
  let f = formatters.get(key);
  if (!f) {
    try {
      f = new IntlMessageFormat(src, i18n.locale === "ar-XB" || i18n.locale === "en-XA" ? "en" : i18n.locale);
    } catch (e) {
      console.warn(`i18n: bad message ${key}:`, e);
      return src;
    }
    formatters.set(key, f);
  }
  try {
    return String(f.format(values as Record<string, string>));
  } catch (e) {
    console.warn(`i18n: can't format ${key}:`, e);
    return src;
  }
}

/** The name of a language in that language: "Italiano", "Deutsch". */
export function languageName(code: string): string {
  if (code === "en-XA") return "Ŝƥéûðö (en-XA)";
  if (code === "ar-XB") return "RTL pseudo (ar-XB)";
  try {
    const n = new Intl.DisplayNames([code], { type: "language" }).of(code);
    return n ? n[0].toLocaleUpperCase(code) + n.slice(1) : code;
  } catch {
    return code;
  }
}

/** Whether the pseudo-languages are offered: in development, or asked for. */
export function pseudoOffered(): boolean {
  if (import.meta.env.DEV) return true;
  try {
    return localStorage.getItem("specola:pseudo") === "1";
  } catch {
    return false;
  }
}

async function overrides(code: string): Promise<Messages> {
  if (!serverLocales.includes(code)) return {};
  try {
    const res = await fetch(`/locales/${encodeURIComponent(code)}.json`, { credentials: "same-origin" });
    return res.ok ? await res.json() : {};
  } catch {
    // Offline, or no such file: the built-in messages.
    return {};
  }
}

function pseudo(m: Messages, code: string): Messages {
  if (code !== "en-XA") return m;
  const map: Record<string, string> = { a: "á", e: "é", i: "î", o: "ö", u: "û", c: "ç", n: "ñ", s: "ŝ", y: "ý", A: "Å", E: "É", O: "Ö" };
  const out: Messages = {};
  for (const [k, v] of Object.entries(m)) {
    if (!v) continue;
    // Accents outside {placeholders} and 'quotes'; a third longer.
    let depth = 0;
    let s = "";
    for (const ch of v) {
      if (ch === "{") depth++;
      if (ch === "}") depth--;
      s += depth === 0 && map[ch] ? map[ch] : ch;
    }
    out[k] = `⟦${s}${"·".repeat(Math.ceil(v.length / 3))}⟧`;
  }
  return out;
}

/** The best language for this user: chosen before, else the browser's. */
function preferred(): string {
  const all = [...i18n.available, ...PSEUDO];
  try {
    const asked = new URLSearchParams(location.search).get("locale");
    if (asked && all.includes(asked)) return asked;
    const saved = localStorage.getItem(KEY);
    if (saved && all.includes(saved)) return saved;
  } catch {
    // Storage unavailable: the browser's.
  }
  for (const l of navigator.languages ?? [navigator.language]) {
    if (i18n.available.includes(l)) return l;
    const base = l.split("-")[0];
    if (i18n.available.includes(base)) return base;
  }
  return "en";
}

/** Switches the app's language; remember: whether it was the user's choice. */
export async function setLocale(code: string, remember = true) {
  let m: Messages = { ...en };
  const base = code === "en-XA" || code === "ar-XB" ? "en" : code;
  const file = builtIn[`../locales/${base}.json`];
  if (file && base !== "en") Object.assign(m, (await file()).default);
  Object.assign(m, await overrides(base));
  m = pseudo(m, code);
  messages = m;
  formatters.clear();
  i18n.locale = code;
  i18n.dir = isRTL(code) ? "rtl" : "ltr";
  document.documentElement.lang = code;
  document.documentElement.dir = i18n.dir;
  i18n.version++;
  if (remember) {
    try {
      localStorage.setItem(KEY, code);
    } catch {
      // Not remembered: the browser's language next time.
    }
  }
}

/** Loads the messages before the app first renders. */
export async function initI18n() {
  try {
    const res = await fetch("/locales/index.json", { credentials: "same-origin" });
    serverLocales = res.ok ? await res.json() : [];
    for (const c of serverLocales) if (!i18n.available.includes(c)) i18n.available.push(c);
  } catch {
    // Offline: the built-in languages.
  }
  await setLocale(preferred(), false);
}

// ---------- formatting, in the app's language ----------

const loc = () => (i18n.locale === "en-XA" || i18n.locale === "ar-XB" ? "en" : i18n.locale);

export function fmtDate(d: string | Date, style: "short" | "medium" | "long" = "medium"): string {
  void i18n.version;
  return new Intl.DateTimeFormat(loc(), { dateStyle: style }).format(new Date(d));
}

export function fmtDateTime(d: string | Date): string {
  void i18n.version;
  return new Intl.DateTimeFormat(loc(), { dateStyle: "medium", timeStyle: "short" }).format(new Date(d));
}

/** "2 hours ago", "yesterday"; past a week, the date. */
export function fmtRelative(d: string | Date, now = Date.now()): string {
  void i18n.version;
  const ms = new Date(d).getTime() - now;
  const abs = Math.abs(ms);
  const rtf = new Intl.RelativeTimeFormat(loc(), { numeric: "auto" });
  const min = 60_000,
    hour = 60 * min,
    day = 24 * hour;
  if (abs < min) return rtf.format(0, "second");
  if (abs < hour) return rtf.format(Math.round(ms / min), "minute");
  if (abs < day) return rtf.format(Math.round(ms / hour), "hour");
  if (abs < 7 * day) return rtf.format(Math.round(ms / day), "day");
  const date = new Date(d);
  const sameYear = date.getFullYear() === new Date(now).getFullYear();
  return new Intl.DateTimeFormat(loc(), sameYear ? { day: "numeric", month: "short" } : { dateStyle: "medium" }).format(date);
}

/** "Giulia, Luca and Marco". */
export function fmtList(items: string[], type: "conjunction" | "disjunction" = "conjunction"): string {
  void i18n.version;
  return new Intl.ListFormat(loc(), { style: "long", type }).format(items);
}

export function fmtNumber(n: number): string {
  void i18n.version;
  return new Intl.NumberFormat(loc()).format(n);
}

/** Bytes in the units people read: 1.5 MB, 2 GB. */
export function fmtBytes(n: number): string {
  void i18n.version;
  const units = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return new Intl.NumberFormat(loc(), {
    style: "unit",
    unit: units[i],
    unitDisplay: "short",
    maximumFractionDigits: i === 0 || n >= 10 ? 0 : 1,
  }).format(n);
}
