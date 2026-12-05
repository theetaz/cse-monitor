// A small ICU MessageFormat subset for the UI catalogues (src/locales):
//
//   "Hello {name}"                                  simple argument
//   "{count, plural, =0 {none} one {# stock} other {# stocks}}"
//   "{side, select, buy {Bought} sell {Sold} other {Traded}}"
//
// Plural categories come from Intl.PluralRules for the active locale, and "#"
// is the number formatted with the locale (Western digits). Nesting is
// allowed inside plural and select branches. Unknown arguments are left as
// "{name}" so a missing value is visible rather than silently empty.

export type MessageValue = string | number | null | undefined;
export type MessageVars = Record<string, MessageValue>;

interface PluralCase {
  key: string;
  text: string;
}

/** Index of the brace that closes the one at `open`, or -1. */
function matchBrace(s: string, open: number): number {
  let depth = 0;
  for (let i = open; i < s.length; i++) {
    if (s[i] === "{") depth++;
    else if (s[i] === "}") {
      depth--;
      if (depth === 0) return i;
    }
  }
  return -1;
}

/** Parses "one {...} other {...}" into cases. */
function parseCases(body: string): PluralCase[] {
  const cases: PluralCase[] = [];
  let i = 0;
  while (i < body.length) {
    while (i < body.length && /\s/.test(body[i])) i++;
    const start = i;
    while (i < body.length && body[i] !== "{" && !/\s/.test(body[i])) i++;
    const key = body.slice(start, i);
    while (i < body.length && /\s/.test(body[i])) i++;
    if (body[i] !== "{") break;
    const close = matchBrace(body, i);
    if (close < 0) break;
    cases.push({ key, text: body.slice(i + 1, close) });
    i = close + 1;
  }
  return cases;
}

const pluralRules = new Map<string, Intl.PluralRules>();
const numberFormats = new Map<string, Intl.NumberFormat>();

function rulesFor(locale: string): Intl.PluralRules {
  let r = pluralRules.get(locale);
  if (!r) {
    r = new Intl.PluralRules(locale);
    pluralRules.set(locale, r);
  }
  return r;
}

function numberFor(locale: string): Intl.NumberFormat {
  let f = numberFormats.get(locale);
  if (!f) {
    f = new Intl.NumberFormat(`${locale}-u-nu-latn`, { maximumFractionDigits: 2 });
    numberFormats.set(locale, f);
  }
  return f;
}

function formatArgument(inner: string, vars: MessageVars, locale: string, raw: string): string {
  const comma = inner.indexOf(",");
  if (comma < 0) {
    const name = inner.trim();
    const v = vars[name];
    return v === undefined || v === null ? raw : String(v);
  }
  const name = inner.slice(0, comma).trim();
  const rest = inner.slice(comma + 1);
  const comma2 = rest.indexOf(",");
  if (comma2 < 0) return raw;
  const kind = rest.slice(0, comma2).trim();
  const cases = parseCases(rest.slice(comma2 + 1));
  const value = vars[name];
  if (kind === "plural") {
    const n = typeof value === "number" ? value : Number(value);
    if (!Number.isFinite(n)) return raw;
    const exact = cases.find((c) => c.key === `=${n}`);
    const category = rulesFor(locale).select(n);
    const chosen = exact ?? cases.find((c) => c.key === category) ?? cases.find((c) => c.key === "other");
    if (!chosen) return raw;
    return formatMessage(chosen.text, vars, locale, numberFor(locale).format(n));
  }
  if (kind === "select") {
    const key = value === undefined || value === null ? "other" : String(value);
    const chosen = cases.find((c) => c.key === key) ?? cases.find((c) => c.key === "other");
    return chosen ? formatMessage(chosen.text, vars, locale) : raw;
  }
  return raw;
}

/** Formats a catalogue message with arguments for a locale. */
export function formatMessage(msg: string, vars: MessageVars = {}, locale = "en", hash?: string): string {
  if (!msg.includes("{") && (hash === undefined || !msg.includes("#"))) return msg;
  let out = "";
  let i = 0;
  while (i < msg.length) {
    const ch = msg[i];
    if (ch === "{") {
      const close = matchBrace(msg, i);
      if (close < 0) {
        out += msg.slice(i);
        break;
      }
      out += formatArgument(msg.slice(i + 1, close), vars, locale, msg.slice(i, close + 1));
      i = close + 1;
      continue;
    }
    if (ch === "#" && hash !== undefined) {
      out += hash;
      i++;
      continue;
    }
    out += ch;
    i++;
  }
  return out;
}

/** Top-level argument names a message uses (for catalogue checks). */
export function messageArguments(msg: string): string[] {
  const names = new Set<string>();
  const walk = (s: string) => {
    let i = 0;
    while (i < s.length) {
      if (s[i] === "{") {
        const close = matchBrace(s, i);
        if (close < 0) return;
        const inner = s.slice(i + 1, close);
        const comma = inner.indexOf(",");
        names.add((comma < 0 ? inner : inner.slice(0, comma)).trim());
        if (comma >= 0) {
          const rest = inner.slice(comma + 1);
          const comma2 = rest.indexOf(",");
          if (comma2 >= 0) for (const c of parseCases(rest.slice(comma2 + 1))) walk(c.text);
        }
        i = close + 1;
      } else i++;
    }
  };
  walk(msg);
  return [...names].sort();
}
