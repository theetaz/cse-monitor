import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { ExternalLink, Info } from "lucide-react";
import { glossaryEntry, glossaryGroupLabel, localizeEntry, type GlossaryEntry } from "@/lib/glossary";
import { useT } from "@/lib/i18n";
import { openHelp } from "@/lib/help";
import { cn } from "@/lib/utils";

const WIDTH = 300;

/** Body of a glossary popover; also used by the help panel list. */
export function GlossaryCard({ entry: source, compact }: { entry: GlossaryEntry; compact?: boolean }) {
  const t = useT();
  const entry = localizeEntry(source);
  return (
    <div className="space-y-1.5 text-[11.5px] leading-snug normal-case tracking-normal">
      <div className="flex items-baseline justify-between gap-2">
        <span className="font-semibold text-foreground">{entry.term}</span>
        <span className="shrink-0 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">{glossaryGroupLabel(entry.group)}</span>
      </div>
      <p className="font-normal text-foreground/85">{entry.definition}</p>
      {entry.formula && (
        <p className="rounded-[2px] border border-border bg-secondary/60 px-1.5 py-1 font-mono text-[10.5px] font-normal text-foreground/90">
          {entry.formula}
        </p>
      )}
      {entry.read && !compact && <p className="font-normal text-muted-foreground">{entry.read}</p>}
      {entry.link && !compact && (
        <a
          href={entry.link}
          target="_blank"
          rel="noreferrer noopener"
          className="inline-flex items-center gap-1 font-normal text-primary hover:underline"
        >
          {t("help.furtherReading")} <ExternalLink className="h-3 w-3" />
        </a>
      )}
    </div>
  );
}

/**
 * Small "i" button that explains a metric from the central glossary. Renders
 * nothing when the key is unknown, so it is safe to drop next to any header.
 * Clicks do not bubble, so it can sit inside sortable table headers.
 */
export function MetricInfo({
  metric,
  className,
  children,
}: {
  metric: string;
  className?: string;
  /** Optional custom trigger content (defaults to an info icon). */
  children?: ReactNode;
}) {
  const t = useT();
  const source = glossaryEntry(metric);
  const entry = source ? localizeEntry(source) : undefined;
  const btn = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null);

  const place = useCallback(() => {
    const r = btn.current?.getBoundingClientRect();
    if (!r) return;
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const width = Math.min(WIDTH, vw - 16);
    const left = Math.max(8, Math.min(r.left + r.width / 2 - width / 2, vw - width - 8));
    const height = panel.current?.offsetHeight ?? 180;
    const below = r.bottom + 6;
    const top = below + height > vh - 8 && r.top - height - 6 > 8 ? r.top - height - 6 : below;
    setPos({ top, left });
  }, []);

  useLayoutEffect(() => {
    if (open) place();
  }, [open, place]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      const t = e.target as Node;
      if (panel.current?.contains(t) || btn.current?.contains(t)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        btn.current?.focus();
      }
    };
    const close = () => setOpen(false);
    document.addEventListener("pointerdown", onDown, true);
    document.addEventListener("keydown", onKey);
    window.addEventListener("resize", close);
    window.addEventListener("scroll", close, true);
    return () => {
      document.removeEventListener("pointerdown", onDown, true);
      document.removeEventListener("keydown", onKey);
      window.removeEventListener("resize", close);
      window.removeEventListener("scroll", close, true);
    };
  }, [open]);

  if (!entry) return children ? <>{children}</> : null;

  return (
    <>
      <button
        ref={btn}
        type="button"
        aria-label={t("help.whatIs", { term: entry.term })}
        aria-expanded={open}
        onClick={(e) => {
          e.stopPropagation();
          e.preventDefault();
          setOpen((o) => !o);
        }}
        className={cn(
          "inline-flex items-center rounded-[2px] text-muted-foreground/60 hover:text-primary focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
          open && "text-primary",
          className
        )}
      >
        {children ?? <Info className="h-2.5 w-2.5" />}
      </button>
      {open &&
        createPortal(
          <div
            ref={panel}
            role="dialog"
            aria-label={entry.term}
            onClick={(e) => e.stopPropagation()}
            style={{ top: pos?.top ?? -9999, left: pos?.left ?? -9999, width: Math.min(WIDTH, window.innerWidth - 16) }}
            className="fixed z-[80] rounded-[3px] border border-border bg-popover p-2.5 text-popover-foreground shadow-xl"
          >
            <GlossaryCard entry={source ?? entry} />
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                openHelp({ tab: "glossary", query: entry.short ?? entry.term });
              }}
              className="mt-2 block text-[10.5px] text-muted-foreground hover:text-foreground"
            >
              {t("help.openFullGlossary")}
            </button>
          </div>,
          document.body
        )}
    </>
  );
}
