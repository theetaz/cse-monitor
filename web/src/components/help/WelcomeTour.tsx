import { useCallback, useEffect, useLayoutEffect, useState, type CSSProperties } from "react";
import { onTourRequest, readFlag, writeFlag } from "@/lib/help";

const DONE_KEY = "cse:tour:v1";

interface Step {
  target?: string;
  title: string;
  body: string;
}

const STEPS: Step[] = [
  {
    title: "Welcome to CSE Terminal",
    body: "A live research monitor for the Colombo Stock Exchange: prices, filings, valuation and alerts in one place. This short tour shows where things are. Nothing here is investment advice.",
  },
  {
    target: '[data-tour="desks"]',
    title: "Desks",
    body: "Each tab is a workspace: Markets (tape, heat map, screener), Equity profiles, Investors, Portfolio, Alerts and more. On a phone, swipe the strip sideways.",
  },
  {
    target: '[data-tour="search"]',
    title: "Search anything",
    body: "Type a ticker (JKH, COMB), a company, a sector or a desk code. Shortcut: Ctrl/⌘ + K or /.",
  },
  {
    target: '[data-tour="bell"]',
    title: "Alerts and notifications",
    body: "Set price, technical, valuation and filing alerts in the Alerts desk. Fired alerts land here, as toasts, and as push notifications on devices you enable.",
  },
  {
    target: '[data-tour="help"]',
    title: "Help and glossary",
    body: "Every metric has a plain definition and formula: tap the small ⓘ next to a column or KPI, or open the glossary here (shortcut ?). You can replay this tour from the help panel.",
  },
];

function visibleRect(selector?: string): DOMRect | null {
  if (!selector) return null;
  const el = document.querySelector(selector);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  if (r.width === 0 || r.height === 0) return null;
  return r;
}

/** First-run walkthrough; replayable from the help panel. */
export function WelcomeTour() {
  const [step, setStep] = useState<number | null>(null);
  const [rect, setRect] = useState<DOMRect | null>(null);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.has("popout") || readFlag(DONE_KEY)) return undefined;
    const t = window.setTimeout(() => setStep(0), 1200);
    return () => window.clearTimeout(t);
  }, []);

  useEffect(() => onTourRequest(() => setStep(0)), []);

  const current = step === null ? null : STEPS[step];

  const measure = useCallback(() => setRect(visibleRect(current?.target)), [current]);
  useLayoutEffect(() => {
    measure();
  }, [measure]);
  useEffect(() => {
    if (step === null) return undefined;
    window.addEventListener("resize", measure);
    return () => window.removeEventListener("resize", measure);
  }, [step, measure]);

  const finish = useCallback(() => {
    writeFlag(DONE_KEY, new Date().toISOString());
    setStep(null);
  }, []);

  useEffect(() => {
    if (step === null) return undefined;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") finish();
      else if (e.key === "ArrowRight") setStep((s) => (s === null ? s : Math.min(s + 1, STEPS.length - 1)));
      else if (e.key === "ArrowLeft") setStep((s) => (s === null ? s : Math.max(s - 1, 0)));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [step, finish]);

  if (step === null || !current) return null;

  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const width = Math.min(320, vw - 24);
  let cardStyle: CSSProperties;
  if (rect) {
    const left = Math.max(12, Math.min(rect.left + rect.width / 2 - width / 2, vw - width - 12));
    const below = rect.bottom + 10;
    cardStyle = below + 190 < vh ? { top: below, left, width } : { bottom: vh - rect.top + 10, left, width };
  } else {
    cardStyle = { top: "50%", left: "50%", width, transform: "translate(-50%, -50%)" };
  }
  const last = step === STEPS.length - 1;

  return (
    <div className="fixed inset-0 z-[95]" role="dialog" aria-modal="true" aria-label={current.title}>
      {rect ? (
        <div
          className="pointer-events-none absolute rounded-[3px] ring-2 ring-primary transition-all duration-200"
          style={{
            top: rect.top - 4,
            left: rect.left - 4,
            width: rect.width + 8,
            height: rect.height + 8,
            boxShadow: "0 0 0 9999px rgba(0,0,0,0.55)",
          }}
        />
      ) : (
        <div className="absolute inset-0 bg-black/55" />
      )}
      <div className="absolute border border-primary/60 bg-card p-3 shadow-2xl" style={cardStyle}>
        <div className="mb-1 flex items-center justify-between">
          <span className="font-mono text-[10px] uppercase tracking-wider text-primary">
            {step + 1} / {STEPS.length}
          </span>
          <button type="button" onClick={finish} className="text-[10.5px] text-muted-foreground hover:text-foreground">
            Skip
          </button>
        </div>
        <h2 className="text-[13px] font-semibold text-foreground">{current.title}</h2>
        <p className="mt-1 text-[11.5px] leading-snug text-muted-foreground">{current.body}</p>
        <div className="mt-3 flex justify-end gap-1.5">
          {step > 0 && (
            <button
              type="button"
              onClick={() => setStep(step - 1)}
              className="h-7 rounded-[2px] border border-input px-3 text-xs hover:bg-accent"
            >
              Back
            </button>
          )}
          <button
            type="button"
            autoFocus
            onClick={() => (last ? finish() : setStep(step + 1))}
            className="h-7 rounded-[2px] bg-primary px-3 text-xs font-medium text-primary-foreground hover:bg-primary/90"
          >
            {last ? "Done" : "Next"}
          </button>
        </div>
      </div>
    </div>
  );
}
