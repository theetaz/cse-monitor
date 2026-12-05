import { useCallback, useEffect, useLayoutEffect, useState, type CSSProperties } from "react";
import { onTourRequest, readFlag, writeFlag } from "@/lib/help";
import { useT, type TKey } from "@/lib/i18n";

const DONE_KEY = "cse:tour:v1";

interface Step {
  target?: string;
  title: TKey;
  body: TKey;
}

const STEPS: Step[] = [
  { title: "tour.welcomeTitle", body: "tour.welcomeBody" },
  { target: '[data-tour="desks"]', title: "tour.desksTitle", body: "tour.desksBody" },
  { target: '[data-tour="search"]', title: "tour.searchTitle", body: "tour.searchBody" },
  { target: '[data-tour="bell"]', title: "tour.bellTitle", body: "tour.bellBody" },
  { target: '[data-tour="language"], [data-tour="more"]', title: "tour.langTitle", body: "tour.langBody" },
  { target: '[data-tour="help"], [data-tour="more"]', title: "tour.helpTitle", body: "tour.helpBody" },
];

function visibleRect(selector?: string): DOMRect | null {
  if (!selector) return null;
  // A control can have a phone and a desktop placement; use whichever is shown.
  for (const el of document.querySelectorAll(selector)) {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) return r;
  }
  return null;
}

/** First-run walkthrough; replayable from the help panel. */
export function WelcomeTour() {
  const t = useT();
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
    <div className="fixed inset-0 z-[95]" role="dialog" aria-modal="true" aria-label={t(current.title)}>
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
            {t("common.skip")}
          </button>
        </div>
        <h2 className="text-[13px] font-semibold text-foreground">{t(current.title)}</h2>
        <p className="mt-1 text-[11.5px] leading-snug text-muted-foreground">{t(current.body)}</p>
        <div className="mt-3 flex justify-end gap-1.5">
          {step > 0 && (
            <button
              type="button"
              onClick={() => setStep(step - 1)}
              className="h-7 rounded-[2px] border border-input px-3 text-xs hover:bg-accent"
            >
              {t("common.back")}
            </button>
          )}
          <button
            type="button"
            autoFocus
            onClick={() => (last ? finish() : setStep(step + 1))}
            className="h-7 rounded-[2px] bg-primary px-3 text-xs font-medium text-primary-foreground hover:bg-primary/90"
          >
            {last ? t("common.done") : t("common.next")}
          </button>
        </div>
      </div>
    </div>
  );
}
