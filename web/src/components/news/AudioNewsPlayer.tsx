import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Headphones, Pause, Play, SkipBack, SkipForward, Square } from "lucide-react";
import { api, type MarketOverview, type NewsItem } from "@/lib/api";
import { cn } from "@/lib/utils";
import { languageInfo, t, tEnglish, useLang, type Lang, type MessageVars, type TKey } from "@/lib/i18n";

export interface Segment {
  id: string;
  label: string;
  text: string;
  /** Language the text is written in: the brief follows the voice, headlines are read as published (English). */
  lang: Lang;
}

function spokenNumber(v: number, dp = 2): string {
  return v.toLocaleString("en-GB", { minimumFractionDigits: dp, maximumFractionDigits: dp });
}

/** Speech locales tried for each UI language, best first. */
const VOICE_LOCALES: Record<Lang, string[]> = {
  en: ["en-LK", "en-IN", "en-GB", "en-US"],
  si: ["si-LK"],
  ta: ["ta-LK", "ta-IN"],
};

/** The browser voice for a language: an exact locale first, then any voice of that language. */
export function pickVoice(voices: SpeechSynthesisVoice[], lang: Lang): SpeechSynthesisVoice | undefined {
  const norm = (v: SpeechSynthesisVoice) => v.lang.replace("_", "-").toLowerCase();
  for (const loc of VOICE_LOCALES[lang]) {
    const v = voices.find((x) => norm(x) === loc.toLowerCase());
    if (v) return v;
  }
  return voices.find((v) => norm(v).split("-")[0] === lang);
}

/**
 * Builds the spoken script: a short market brief in `lang` (the language of the chosen
 * voice), then the headlines, which are read as published.
 */
export function buildScript(news: NewsItem[], overview: MarketOverview | undefined, lang: Lang, max = 12): Segment[] {
  const say = (key: TKey, vars?: MessageVars) => (lang === "en" ? tEnglish(key, vars) : t(key, vars));
  const out: Segment[] = [];
  if (overview?.aspi?.value) {
    const move = (p: number) =>
      p > 0
        ? say("audio.speech.up", { pct: spokenNumber(Math.abs(p)) })
        : p < 0
          ? say("audio.speech.down", { pct: spokenNumber(Math.abs(p)) })
          : say("audio.speech.unchanged");
    const parts = [say("audio.speech.aspi", { value: spokenNumber(overview.aspi.value), move: move(overview.aspi.pct) })];
    if (overview.snp?.value) {
      parts.push(say("audio.speech.sl20", { value: spokenNumber(overview.snp.value), move: move(overview.snp.pct) }));
    }
    if (overview.breadth && (overview.breadth.advancers || overview.breadth.decliners)) {
      parts.push(say("audio.speech.breadth", { up: overview.breadth.advancers, down: overview.breadth.decliners }));
    }
    out.push({
      id: "brief",
      label: t("audio.briefLabel", { status: overview.marketStatus || "CSE" }),
      text: `${say("audio.speech.intro")} ${parts.join(" ")}`,
      lang,
    });
  }
  for (const n of news.slice(0, max)) {
    const summary = (n.summary ?? "").replace(/\s+/g, " ").trim();
    const short = summary.length > 220 ? `${summary.slice(0, 220).replace(/\s\S*$/, "")}.` : summary;
    out.push({
      id: n.link || n.title,
      label: n.title,
      text: tEnglish("audio.speech.headline", { source: n.source, title: n.title, summary: short && short !== n.title ? ` ${short}` : "" }),
      lang: "en",
    });
  }
  return out;
}

/** The browser's voices, updated when they finish loading (Chrome loads them asynchronously). */
function useVoices(supported: boolean): SpeechSynthesisVoice[] {
  const [voices, setVoices] = useState<SpeechSynthesisVoice[]>(() => (supported ? window.speechSynthesis.getVoices() : []));
  useEffect(() => {
    if (!supported) return;
    const update = () => setVoices(window.speechSynthesis.getVoices());
    update();
    window.speechSynthesis.addEventListener("voiceschanged", update);
    return () => window.speechSynthesis.removeEventListener("voiceschanged", update);
  }, [supported]);
  return voices;
}

type State = "idle" | "playing" | "paused";

/**
 * Reads the market brief and news headlines aloud with the browser's own
 * speech synthesis (N8). No audio leaves the device and no external
 * text-to-speech service is called.
 */
export function AudioNewsPlayer({ news }: { news: NewsItem[] }) {
  const supported = typeof window !== "undefined" && "speechSynthesis" in window && "SpeechSynthesisUtterance" in window;
  const overviewQ = useQuery({ queryKey: ["overview"], queryFn: api.overview, staleTime: 60_000, enabled: supported });
  const uiLang = useLang();
  const voices = useVoices(supported);
  // A voice in the UI language when the browser has one; otherwise the brief is read in English.
  const nativeVoice = uiLang === "en" ? undefined : pickVoice(voices, uiLang);
  const briefLang: Lang = uiLang !== "en" && nativeVoice ? uiLang : "en";
  const noNativeVoice = uiLang !== "en" && !nativeVoice;
  const script = useMemo(() => buildScript(news, overviewQ.data, briefLang), [news, overviewQ.data, briefLang, uiLang]);
  const [state, setState] = useState<State>("idle");
  const [index, setIndex] = useState(0);
  const [rate, setRate] = useState(1);
  const [error, setError] = useState("");
  const token = useRef(0);

  const stop = useCallback(() => {
    token.current++;
    if (supported) window.speechSynthesis.cancel();
    setState("idle");
  }, [supported]);

  const speakFrom = useCallback(
    (i: number) => {
      if (!supported || i < 0 || i >= script.length) {
        stop();
        return;
      }
      const my = ++token.current;
      window.speechSynthesis.cancel();
      const seg = script[i];
      const u = new SpeechSynthesisUtterance(seg.text);
      const voice = pickVoice(voices, seg.lang);
      if (voice) u.voice = voice;
      u.lang = voice?.lang ?? (seg.lang === "en" ? "en-GB" : `${seg.lang}-LK`);
      u.rate = rate;
      u.onend = () => {
        if (token.current !== my) return; // skipped or stopped
        if (i + 1 < script.length) speakFrom(i + 1);
        else setState("idle");
      };
      u.onerror = (e) => {
        if (token.current !== my) return;
        setState("idle");
        if (e.error !== "interrupted" && e.error !== "canceled") setError(t("audio.failed", { error: e.error }));
      };
      setIndex(i);
      setError("");
      setState("playing");
      window.speechSynthesis.speak(u);
    },
    [script, rate, stop, supported, voices]
  );

  // Stop speaking when the component goes away.
  useEffect(() => () => {
    token.current++;
    if (supported) window.speechSynthesis.cancel();
  }, [supported]);

  if (!supported) {
    return (
      <span className="font-mono text-[10px] text-muted-foreground" title={t("audio.noSpeech")}>
        {t("audio.na")}
      </span>
    );
  }

  const toggle = () => {
    if (state === "idle") speakFrom(index < script.length ? index : 0);
    else if (state === "playing") {
      window.speechSynthesis.pause();
      setState("paused");
    } else {
      window.speechSynthesis.resume();
      setState("playing");
    }
  };

  const btn = "p-1 text-muted-foreground hover:text-foreground disabled:opacity-40";
  const current = script[index];

  return (
    <div className="flex min-w-0 items-center gap-0.5" role="group" aria-label={t("audio.listen")}>
      <Headphones className={cn("mr-0.5 h-3.5 w-3.5 shrink-0", state !== "idle" ? "text-primary" : "text-muted-foreground")} />
      <button type="button" className={btn} onClick={() => speakFrom(Math.max(0, index - 1))} disabled={script.length === 0 || index === 0} aria-label={t("audio.prev")}>
        <SkipBack className="h-3 w-3" />
      </button>
      <button
        type="button"
        className={cn(btn, "text-foreground")}
        onClick={toggle}
        disabled={script.length === 0}
        aria-label={state === "playing" ? t("audio.pause") : t("audio.play")}
        title={script.length === 0 ? t("audio.noHeadlines") : noNativeVoice ? `${t("audio.playTitle")} · ${t("audio.noVoice", { language: languageInfo(uiLang).native })}` : t("audio.playTitle")}
      >
        {state === "playing" ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
      </button>
      <button type="button" className={btn} onClick={() => speakFrom(index + 1)} disabled={index + 1 >= script.length} aria-label={t("audio.next")}>
        <SkipForward className="h-3 w-3" />
      </button>
      {state !== "idle" && (
        <button type="button" className={btn} onClick={stop} aria-label={t("ai.stop")}>
          <Square className="h-3 w-3" />
        </button>
      )}
      <select
        value={rate}
        onChange={(e) => setRate(Number(e.target.value))}
        className="ml-0.5 h-5 border border-border bg-background px-0.5 font-mono text-[9.5px] text-muted-foreground"
        aria-label={t("audio.rate")}
      >
        {[0.8, 1, 1.2, 1.5].map((r) => (
          <option key={r} value={r}>
            {r}×
          </option>
        ))}
      </select>
      {noNativeVoice && (
        <span className="ml-1 hidden font-mono text-[9.5px] text-amber-600 dark:text-amber-400 sm:inline" title={t("audio.noVoice", { language: languageInfo(uiLang).native })}>
          {t("audio.englishVoice")}
        </span>
      )}
      {error && state === "idle" && <span className="ml-1 font-mono text-[10px] text-rose-500">{error}</span>}
      {state !== "idle" && current && (
        <span className="ml-1 hidden max-w-[220px] truncate font-mono text-[10px] text-muted-foreground xl:inline" aria-live="polite" title={current.label}>
          {index + 1}/{script.length} {current.label}
        </span>
      )}
    </div>
  );
}
