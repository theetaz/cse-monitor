#!/usr/bin/env node
// Catalogue checks for the UI translations (src/locales), run by `typecheck`.
//
// 1. Every language has exactly the English keys (also enforced by the type
//    check in src/locales/check.ts; repeated here for a readable list).
// 2. Each translation uses the same {arguments} as the English message.
// 3. Plural and select messages have an "other" branch and balanced braces.
// 4. Glossary translations (src/locales/<lang>/glossary.json) cover every
//    entry in src/lib/glossary.ts and every field the English entry has.
// 5. The formatter itself: a few hand-worked ICU examples.
//
// Exits non-zero and lists every problem found.
import { readFileSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const localesDir = join(root, "src", "locales");
const LANGS = ["si", "ta"];
const problems = [];

function loadLang(lang) {
  const dir = join(localesDir, lang);
  const out = {};
  for (const f of readdirSync(dir)) {
    if (!f.endsWith(".json") || f === "glossary.json") continue;
    out[f.slice(0, -5)] = JSON.parse(readFileSync(join(dir, f), "utf8"));
  }
  return out;
}

function flatten(obj, prefix = "", out = new Map()) {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (typeof v === "string") out.set(key, v);
    else if (v && typeof v === "object") flatten(v, key, out);
    else problems.push(`${key}: value must be a string or an object`);
  }
  return out;
}

// --- a JS twin of src/lib/i18n/message.ts (parsing only) ---
function matchBrace(s, open) {
  let depth = 0;
  for (let i = open; i < s.length; i++) {
    if (s[i] === "{") depth++;
    else if (s[i] === "}" && --depth === 0) return i;
  }
  return -1;
}

function parseCases(body) {
  const cases = [];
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

/** Returns { args: Set, errors: [] } for a message. */
function analyse(msg) {
  const args = new Set();
  const errors = [];
  const walk = (s) => {
    let i = 0;
    while (i < s.length) {
      if (s[i] === "{") {
        const close = matchBrace(s, i);
        if (close < 0) {
          errors.push("unbalanced braces");
          return;
        }
        const inner = s.slice(i + 1, close);
        const comma = inner.indexOf(",");
        const name = (comma < 0 ? inner : inner.slice(0, comma)).trim();
        if (!/^[A-Za-z_][\w]*$/.test(name)) errors.push(`bad argument name "${name}"`);
        args.add(name);
        if (comma >= 0) {
          const rest = inner.slice(comma + 1);
          const comma2 = rest.indexOf(",");
          const kind = rest.slice(0, comma2).trim();
          if (comma2 < 0 || !["plural", "select"].includes(kind)) errors.push(`unknown format in {${inner}}`);
          else {
            const cases = parseCases(rest.slice(comma2 + 1));
            if (!cases.some((c) => c.key === "other")) errors.push(`{${name}, ${kind}} has no "other" branch`);
            for (const c of cases) walk(c.text);
          }
        }
        i = close + 1;
      } else if (s[i] === "}") {
        errors.push("stray closing brace");
        i++;
      } else i++;
    }
  };
  walk(msg);
  return { args, errors };
}

const same = (a, b) => a.size === b.size && [...a].every((x) => b.has(x));

// --- 1-3: message catalogues ---
const en = flatten(loadLang("en"));
for (const [key, msg] of en) {
  for (const e of analyse(msg).errors) problems.push(`en ${key}: ${e}`);
}
for (const lang of LANGS) {
  const cat = flatten(loadLang(lang));
  for (const key of en.keys()) if (!cat.has(key)) problems.push(`${lang}: missing key ${key}`);
  for (const key of cat.keys()) if (!en.has(key)) problems.push(`${lang}: extra key ${key}`);
  for (const [key, msg] of cat) {
    if (!en.has(key)) continue;
    const mine = analyse(msg);
    for (const e of mine.errors) problems.push(`${lang} ${key}: ${e}`);
    const theirs = analyse(en.get(key));
    if (!same(mine.args, theirs.args)) {
      problems.push(`${lang} ${key}: arguments {${[...mine.args].join(", ")}} differ from English {${[...theirs.args].join(", ")}}`);
    }
    if (msg.trim() === "") problems.push(`${lang} ${key}: empty translation`);
  }
}

// --- 4: glossary ---
const glossarySrc = readFileSync(join(root, "src", "lib", "glossary.ts"), "utf8");
const body = glossarySrc.slice(glossarySrc.indexOf("export const GLOSSARY"));
const entries = [];
for (const m of body.matchAll(/\{\s*key: "([^"]+)"([\s\S]*?)\n  \},/g)) {
  const text = m[2];
  entries.push({
    key: m[1],
    fields: ["term", "short", "definition", "formula", "read"].filter((f) => new RegExp(`\\b${f}: `).test(text)),
  });
}
if (entries.length < 10) problems.push(`glossary: parsed only ${entries.length} entries from src/lib/glossary.ts`);
for (const lang of LANGS) {
  const g = JSON.parse(readFileSync(join(localesDir, lang, "glossary.json"), "utf8"));
  const known = new Set(entries.map((e) => e.key));
  for (const e of entries) {
    const t = g[e.key];
    if (!t) {
      problems.push(`${lang} glossary: missing entry ${e.key}`);
      continue;
    }
    // "short" names are usually abbreviations (P/E, RSI) and may stay in English.
    for (const f of e.fields) if (f !== "short" && !t[f]) problems.push(`${lang} glossary ${e.key}: missing ${f}`);
  }
  for (const k of Object.keys(g)) if (!known.has(k)) problems.push(`${lang} glossary: unknown entry ${k}`);
}

// --- 5: formatter examples (mirrors src/lib/i18n/message.ts) ---
function format(msg, vars, locale) {
  const rules = new Intl.PluralRules(locale);
  const num = new Intl.NumberFormat(`${locale}-u-nu-latn`, { maximumFractionDigits: 2 });
  const run = (s, hash) => {
    let out = "";
    for (let i = 0; i < s.length; ) {
      if (s[i] === "{") {
        const close = matchBrace(s, i);
        const inner = s.slice(i + 1, close);
        const c1 = inner.indexOf(",");
        if (c1 < 0) out += vars[inner.trim()] ?? `{${inner}}`;
        else {
          const name = inner.slice(0, c1).trim();
          const rest = inner.slice(c1 + 1);
          const c2 = rest.indexOf(",");
          const kind = rest.slice(0, c2).trim();
          const cases = parseCases(rest.slice(c2 + 1));
          const v = vars[name];
          const pick =
            kind === "plural"
              ? cases.find((c) => c.key === `=${v}`) ?? cases.find((c) => c.key === rules.select(v)) ?? cases.find((c) => c.key === "other")
              : cases.find((c) => c.key === String(v)) ?? cases.find((c) => c.key === "other");
          out += run(pick.text, kind === "plural" ? num.format(v) : undefined);
        }
        i = close + 1;
      } else if (s[i] === "#" && hash !== undefined) {
        out += hash;
        i++;
      } else out += s[i++];
    }
    return out;
  };
  return run(msg);
}
const examples = [
  ["{count, plural, one {# stock} other {# stocks}}", { count: 1 }, "en", "1 stock"],
  ["{count, plural, one {# stock} other {# stocks}}", { count: 1200 }, "en", "1,200 stocks"],
  ["{count, plural, =0 {none} one {# stock} other {# stocks}}", { count: 0 }, "en", "none"],
  ["{count, plural, one {# பங்கு} other {# பங்குகள்}}", { count: 3 }, "ta", "3 பங்குகள்"],
  ["{side, select, buy {Bought {n}} other {Sold {n}}}", { side: "buy", n: "5" }, "en", "Bought 5"],
];
for (const [msg, vars, locale, want] of examples) {
  const got = format(msg, vars, locale);
  if (got !== want) problems.push(`formatter: ${JSON.stringify(msg)} with ${JSON.stringify(vars)} gave "${got}", want "${want}"`);
}

if (problems.length) {
  console.error(`i18n check failed (${problems.length}):`);
  for (const p of problems) console.error(`  - ${p}`);
  process.exit(1);
}
console.log(`i18n check passed: ${en.size} keys × ${LANGS.length + 1} languages, ${entries.length} glossary entries.`);
