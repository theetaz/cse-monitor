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
