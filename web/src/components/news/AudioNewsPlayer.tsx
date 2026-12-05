import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Headphones, Pause, Play, SkipBack, SkipForward, Square } from "lucide-react";
import { api, type MarketOverview, type NewsItem } from "@/lib/api";
import { cn } from "@/lib/utils";

export interface Segment {
  id: string;
  label: string;
  text: string;
}

function spokenNumber(v: number, dp = 2): string {
  return v.toLocaleString("en-GB", { minimumFractionDigits: dp, maximumFractionDigits: dp });
}

/** Builds the spoken script: a short market brief, then the headlines. */
export function buildScript(news: NewsItem[], overview?: MarketOverview, max = 12): Segment[] {
  const out: Segment[] = [];
  if (overview?.aspi?.value) {
    const dir = (p: number) => (p > 0 ? "up" : p < 0 ? "down" : "unchanged");
    const parts = [
      `The All Share Price Index is at ${spokenNumber(overview.aspi.value)}, ${dir(overview.aspi.pct)}${
        overview.aspi.pct ? ` ${spokenNumber(Math.abs(overview.aspi.pct))} percent` : ""
      }.`,
    ];
    if (overview.snp?.value) {
      parts.push(`The S and P Sri Lanka 20 is at ${spokenNumber(overview.snp.value)}, ${dir(overview.snp.pct)}${
        overview.snp.pct ? ` ${spokenNumber(Math.abs(overview.snp.pct))} percent` : ""
      }.`);
    }
    if (overview.breadth && (overview.breadth.advancers || overview.breadth.decliners)) {
      parts.push(`${overview.breadth.advancers} shares advanced and ${overview.breadth.decliners} declined.`);
    }
    out.push({ id: "brief", label: `Market brief (${overview.marketStatus || "CSE"})`, text: `Colombo market brief. ${parts.join(" ")}` });
  }
  for (const n of news.slice(0, max)) {
    const summary = (n.summary ?? "").replace(/\s+/g, " ").trim();
    const short = summary.length > 220 ? `${summary.slice(0, 220).replace(/\s\S*$/, "")}.` : summary;
    out.push({
      id: n.link || n.title,
      label: n.title,
      text: `From ${n.source}. ${n.title}.${short && short !== n.title ? ` ${short}` : ""}`,
    });
  }
  return out;
}

function pickVoice(): SpeechSynthesisVoice | undefined {
  const voices = window.speechSynthesis.getVoices();
  const pref = ["en-LK", "en-IN", "en-GB", "en-US"];
  for (const lang of pref) {
    const v = voices.find((x) => x.lang.replace("_", "-").toLowerCase() === lang.toLowerCase());
    if (v) return v;
  }
  return voices.find((v) => v.lang.toLowerCase().startsWith("en"));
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
  const script = useMemo(() => buildScript(news, overviewQ.data), [news, overviewQ.data]);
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
      const u = new SpeechSynthesisUtterance(script[i].text);
      const voice = pickVoice();
      if (voice) u.voice = voice;
      u.lang = voice?.lang ?? "en-GB";
      u.rate = rate;
      u.onend = () => {
        if (token.current !== my) return; // skipped or stopped
        if (i + 1 < script.length) speakFrom(i + 1);
        else setState("idle");
      };
      u.onerror = (e) => {
        if (token.current !== my) return;
        setState("idle");
        if (e.error !== "interrupted" && e.error !== "canceled") setError(`speech failed: ${e.error}`);
      };
      setIndex(i);
      setError("");
      setState("playing");
      window.speechSynthesis.speak(u);
    },
    [script, rate, stop, supported]
  );

  // Stop speaking when the component goes away.
  useEffect(() => () => {
    token.current++;
    if (supported) window.speechSynthesis.cancel();
  }, [supported]);

  if (!supported) {
    return (
      <span className="font-mono text-[10px] text-muted-foreground" title="This browser has no built-in speech synthesis">
        audio n/a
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
    <div className="flex min-w-0 items-center gap-0.5" role="group" aria-label="Listen to the news">
      <Headphones className={cn("mr-0.5 h-3.5 w-3.5 shrink-0", state !== "idle" ? "text-primary" : "text-muted-foreground")} />
      <button type="button" className={btn} onClick={() => speakFrom(Math.max(0, index - 1))} disabled={script.length === 0 || index === 0} aria-label="Previous item">
        <SkipBack className="h-3 w-3" />
      </button>
      <button
        type="button"
        className={cn(btn, "text-foreground")}
        onClick={toggle}
        disabled={script.length === 0}
        aria-label={state === "playing" ? "Pause" : "Play the news aloud"}
        title={script.length === 0 ? "No headlines to read" : "Read the brief and headlines aloud (browser speech)"}
      >
        {state === "playing" ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
      </button>
      <button type="button" className={btn} onClick={() => speakFrom(index + 1)} disabled={index + 1 >= script.length} aria-label="Next item">
        <SkipForward className="h-3 w-3" />
      </button>
      {state !== "idle" && (
        <button type="button" className={btn} onClick={stop} aria-label="Stop">
          <Square className="h-3 w-3" />
        </button>
      )}
      <select
        value={rate}
        onChange={(e) => setRate(Number(e.target.value))}
        className="ml-0.5 h-5 border border-border bg-background px-0.5 font-mono text-[9.5px] text-muted-foreground"
        aria-label="Speaking rate"
      >
        {[0.8, 1, 1.2, 1.5].map((r) => (
          <option key={r} value={r}>
            {r}×
          </option>
        ))}
      </select>
      {error && state === "idle" && <span className="ml-1 font-mono text-[10px] text-rose-500">{error}</span>}
      {state !== "idle" && current && (
        <span className="ml-1 hidden max-w-[220px] truncate font-mono text-[10px] text-muted-foreground xl:inline" aria-live="polite" title={current.label}>
          {index + 1}/{script.length} {current.label}
        </span>
      )}
    </div>
  );
}
