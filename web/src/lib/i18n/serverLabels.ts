// Translations for labels the server sends in English. Each helper looks a label up by a stable
// key (an id, code or kind the API already returns) in the "server" namespace and falls back to
// the server's own English text when the key is unknown, the payload predates the key, or the
// interface is in English. The English text always comes from the server, so it cannot drift.

import { currentLang, tDynamic, type MessageVars } from "@/lib/i18n";
import { sectorKey } from "@/lib/sectors";

function srv(key: string, fallback: string, vars?: MessageVars): string {
  if (currentLang() === "en" || !fallback) return fallback;
  return tDynamic(`server.${key}`, fallback, vars);
}

/** Template keys whose text needs the server's params; without them the English stays. */
function srvParams(key: string, fallback: string, params: Record<string, string> | undefined): string {
  if (!params) return fallback;
  return srv(key, fallback, params);
}

// ---- Sectors ----

/** Official CSE industry group name (GICS) in the interface language. */
export function sectorLabel(name: string | null | undefined): string {
  if (!name) return "";
  return srv(`sector.${sectorKey(name).replace(/ /g, "_")}`, name);
}

// ---- Screener ----

export function presetLabel(p: { id: string; label: string }): string {
  return srv(`preset.${p.id}.label`, p.label);
}

export function presetDescription(p: { id: string; description: string }): string {
  // The most-active description carries its row cap; read it back from the English text.
  const n = /\b(\d+)\b/.exec(p.description)?.[1];
  return srv(`preset.${p.id}.desc`, p.description, n ? { n } : undefined);
}

interface SignalLike {
  code: string;
  label: string;
  detail: string;
  params?: Record<string, string>;
}

/** Signal chips whose text includes a value. */
const LABEL_HAS_VALUE = new Set(["turnover_surge", "volume_spike", "rsi_overbought", "rsi_oversold"]);

/** Short signal chip text ("T/O 3.1×"). */
export function signalLabel(s: SignalLike): string {
  const key = `signal.${s.code}.label`;
  return LABEL_HAS_VALUE.has(s.code) ? srvParams(key, s.label, s.params) : srv(key, s.label);
}

/** Signal explanation, rebuilt from its params. */
export function signalDetail(s: SignalLike): string {
  return srvParams(`signal.${s.code}.detail`, s.detail, s.params);
}

/** Signal name and rule from the filter catalogue. */
export function signalCatalogLabel(c: { code: string; label: string }): string {
  return srv(`signalCat.${c.code}.label`, c.label);
}
export function signalCatalogRule(c: { code: string; rule: string }): string {
  return srv(`signalCat.${c.code}.rule`, c.rule);
}

// ---- Alerts ----

export function alertKindLabel(k: { kind: string; label: string }): string {
  return srv(`alertKind.${k.kind}.label`, k.label);
}
export function alertKindDescription(k: { kind: string; description: string }): string {
  return srv(`alertKind.${k.kind}.desc`, k.description);
}
export function alertThresholdLabel(k: { kind: string; thresholdLabel?: string }): string {
  return srv(`alertKind.${k.kind}.threshold`, k.thresholdLabel ?? "");
}
export function alertBasis(k: { kind: string; basis: string }): string {
  return srv(`alertKind.${k.kind}.basis`, k.basis);
}
export function alertConditionLabel(kind: string, o: { value: string; label: string }): string {
  return srv(`alertCond.${kind}.${o.value}`, o.label);
}
export function alertCategoryLabel(o: { value: string; label: string }): string {
  return srv(`alertCat.${o.value}`, o.label);
}
export function alertRepeatLabel(o: { value: string; label: string }): string {
  return srv(`alertRepeat.${o.value}`, o.label);
}
export function alertScopeLabel(o: { value: string; label: string }): string {
  return srv(`alertScope.${o.value}`, o.label);
}
export function alertTopicLabel(tp: { key: string; label: string }): string {
  return srv(`topic.${tp.key}.label`, tp.label);
}
export function alertTopicDescription(tp: { key: string; description: string }): string {
  return srv(`topic.${tp.key}.desc`, tp.description);
}
export function alertEvaluationNote(text: string): string {
  return srv("alertEvaluation", text);
}

/** A notification title in the interface language, from the titleKey the server stores with it. */
export function notificationTitle(ev: { title: string; data?: Record<string, unknown> }): string {
  const key = ev.data?.titleKey;
  const args = ev.data?.titleArgs;
  if (typeof key !== "string" || !args || typeof args !== "object") return ev.title;
  return srv(`ntf.${key}`, ev.title, args as Record<string, string>);
}

// ---- Scenarios ----

export function scenarioTitle(s: { id?: string; title: string }): string {
  return s.id ? srv(`scenario.${s.id}.title`, s.title) : s.title;
}
export function scenarioCategory(s: { id?: string; category: string }): string {
  return s.id ? srv(`scenario.${s.id}.category`, s.category) : s.category;
}
export function scenarioSummary(s: { id?: string; summary: string }): string {
  return s.id ? srv(`scenario.${s.id}.summary`, s.summary) : s.summary;
}
export function scenarioChannel(s: { id?: string }, index: number, text: string): string {
  return s.id ? srv(`scenario.${s.id}.ch${index}`, text) : text;
}

// ---- Macro, news risk and sentiment heuristics ----

/** Macro ticker label (CBSL, DCS, FRED and CSE series), keyed by the item id. */
export function macroItemLabel(it: { id: string; label: string }): string {
  return srv(`macroItem.${it.id}`, it.label);
}

const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "");

/** World Bank indicator name, keyed by its indicator code. */
export function wbIndicatorName(ind: { id: string; name: string }): string {
  return srv(`wb.${ind.id.replace(/\./g, "_")}.name`, ind.name);
}
export function wbIndicatorNote(ind: { id: string; plainNote: string }): string {
  return srv(`wb.${ind.id.replace(/\./g, "_")}.note`, ind.plainNote);
}

/** Policy-risk band labels; the server sends a fixed set of English band names. */
export function riskBandLabel(label: string | null | undefined): string {
  return label ? srv(`risk.${slug(label)}`, label) : "";
}
export function riskComponentName(c: { id: string; name: string }): string {
  return srv(`riskComp.${c.id}`, c.name);
}

/** Geopolitics news theme (fixed set). */
export function themeLabel(theme: string): string {
  return srv(`theme.${slug(theme)}`, theme);
}

/** Market sentiment band ("Extreme fear" … "Extreme greed"). */
export function sentimentBandLabel(band: string | null | undefined): string {
  return band ? srv(`band.${slug(band)}`, band) : "";
}
export function sentimentComponentLabel(c: { id: string; label: string }): string {
  return srv(`sentiment.${c.id}.label`, c.label);
}
export function sentimentComponentValueLabel(c: { id: string; valueLabel?: string }): string {
  return srv(`sentiment.${c.id}.value`, c.valueLabel ?? "");
}
