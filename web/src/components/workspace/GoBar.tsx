import { useEffect, useMemo, useRef, useState } from "react";
import { CornerDownLeft, TerminalSquare } from "lucide-react";
import type { StockQuote } from "@/lib/api";
import { parseGoCommand, suggestGo, type GoCommand } from "@/lib/workspace/goCommand";
import { cn } from "@/lib/utils";

interface GoBarProps {
  open: boolean;
  initial?: string;
  stocks: StockQuote[];
  onClose: () => void;
  onRun: (cmd: GoCommand) => void;
}

/** Symbol and command entry opened from anywhere with a shortcut. */
export function GoBar({ open, initial = "", stocks, onClose, onRun }: GoBarProps) {
  const [text, setText] = useState(initial);
  const [active, setActive] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (open) {
      setText(initial);
      setActive(0);
      setError(null);
      requestAnimationFrame(() => input.current?.focus());
    }
  }, [open, initial]);

  const suggestions = useMemo(() => suggestGo(text, stocks), [text, stocks]);
  if (!open) return null;

  const run = (cmd: GoCommand | null) => {
    if (!cmd) {
      setError(`Nothing matches “${text.trim()}”. Type a ticker (JKH), a ticker and function (JKH FA) or a desk code (ECST).`);
      return;
    }
    onRun(cmd);
    onClose();
  };

  return (
    <div className="fixed inset-0 z-[85] flex items-start justify-center bg-black/30 px-2 pt-[12vh]" onPointerDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-modal="true" aria-label="Symbol and command entry" className="terminal-modal w-full max-w-lg border border-primary/60 bg-popover shadow-2xl">
        <form
          className="flex items-center gap-2 border-b border-border px-2.5 py-2"
          onSubmit={(e) => {
            e.preventDefault();
            run(suggestions[active] ?? parseGoCommand(text, stocks));
          }}
        >
          <TerminalSquare className="h-4 w-4 shrink-0 text-primary" />
          <input
            ref={input}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setActive(0);
              setError(null);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                e.stopPropagation();
                onClose();
              } else if (e.key === "ArrowDown") {
                e.preventDefault();
                setActive((a) => Math.min(a + 1, Math.max(0, suggestions.length - 1)));
              } else if (e.key === "ArrowUp") {
                e.preventDefault();
                setActive((a) => Math.max(0, a - 1));
              }
            }}
            role="combobox"
            aria-expanded={suggestions.length > 0}
            aria-controls="go-suggestions"
            aria-activedescendant={suggestions[active] ? `go-opt-${active}` : undefined}
            aria-label="Ticker, ticker and function, or desk code"
            placeholder="JKH · JKH FA · COMB GP · ECST · PORT"
            className="h-7 flex-1 bg-transparent font-mono text-[14px] uppercase outline-none placeholder:normal-case placeholder:text-muted-foreground"
            autoComplete="off"
            spellCheck={false}
          />
          <kbd className="inline-flex items-center gap-1 border border-border bg-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
            GO <CornerDownLeft className="h-3 w-3" />
          </kbd>
        </form>
        {suggestions.length > 0 && (
          <ul id="go-suggestions" role="listbox" className="max-h-72 overflow-y-auto py-1">
            {suggestions.map((s, i) => (
              <li
                key={`${s.kind}-${s.label}`}
                id={`go-opt-${i}`}
                role="option"
                aria-selected={i === active}
                onPointerEnter={() => setActive(i)}
                onPointerDown={(e) => {
                  e.preventDefault();
                  run(s);
                }}
                className={cn("cursor-pointer px-3 py-1 font-mono text-[11.5px]", i === active ? "bg-amber-500/15 text-foreground" : "text-muted-foreground")}
              >
                {s.label}
              </li>
            ))}
          </ul>
        )}
        {error && <p className="px-3 py-1.5 text-[11px] text-rose-500">{error}</p>}
        <p className="border-t border-border px-3 py-1 font-mono text-[9.5px] text-muted-foreground">
          Functions: DES profile · GP chart · FA financials · VAL valuation · OWN ownership · PEER peers · SIG signals · TS tear-sheet · ALRT alerts · COMP compare
        </p>
      </div>
    </div>
  );
}
