import { Fragment, type ReactNode } from "react";
import type { AIFact } from "@/lib/api/ai";
import { cn } from "@/lib/utils";

// Renders the small Markdown subset the AI and structured summaries use (headings, bullets,
// tables, bold, italics) as React elements, with [F#] citations as clickable chips. Text is never
// injected as HTML.

interface GroundedTextProps {
  text: string;
  facts?: AIFact[];
  activeFact?: string | null;
  onCite?: (id: string) => void;
  className?: string;
}

const CITE_RE = /\[([FT]\d+(?:\s*[,;]\s*[FT]\d+)*)\]/g;

function factTitle(f?: AIFact): string {
  if (!f) return "Not in the fact list: the model cited an id that does not exist.";
  const src = [f.source, f.asOf, f.page ? `p.${f.page}` : ""].filter(Boolean).join(", ");
  return `${f.subject} · ${f.section} · ${f.label}: ${f.value}${src ? ` (${src})` : ""}`;
}

function inline(text: string, ctx: Omit<GroundedTextProps, "text" | "className">, keyBase: string): ReactNode[] {
  const out: ReactNode[] = [];
  let last = 0;
  let k = 0;
  const pushStyled = (s: string) => {
    // **bold** and _italic_
    const parts = s.split(/(\*\*[^*]+\*\*|_[^_]+_)/g);
    parts.forEach((p) => {
      if (!p) return;
      if (p.startsWith("**") && p.endsWith("**")) out.push(<strong key={`${keyBase}-${k++}`}>{p.slice(2, -2)}</strong>);
      else if (p.length > 2 && p.startsWith("_") && p.endsWith("_"))
        out.push(
          <em key={`${keyBase}-${k++}`} className="text-muted-foreground">
            {p.slice(1, -1)}
          </em>
        );
      else out.push(<Fragment key={`${keyBase}-${k++}`}>{p}</Fragment>);
    });
  };
  for (const m of text.matchAll(CITE_RE)) {
    pushStyled(text.slice(last, m.index));
    const ids = m[1].match(/[FT]\d+/g) || [];
    ids.forEach((id) => {
      const fact = ctx.facts?.find((f) => f.id === id);
      out.push(
        <button
          key={`${keyBase}-${k++}`}
          type="button"
          title={factTitle(fact)}
          onClick={() => ctx.onCite?.(id)}
          className={cn(
            "mx-[1px] inline-flex cursor-pointer items-center border px-1 align-baseline font-mono text-[9px] leading-[14px]",
            !fact
              ? "border-rose-500/50 bg-rose-500/10 text-rose-500 line-through"
              : ctx.activeFact === id
                ? "border-sky-500 bg-sky-500 text-white"
                : "border-sky-500/40 bg-sky-500/10 text-sky-600 hover:bg-sky-500/25 dark:text-sky-400"
          )}
        >
          {id}
        </button>
      );
    });
    last = (m.index ?? 0) + m[0].length;
  }
  pushStyled(text.slice(last));
  return out;
}

export function GroundedText({ text, facts, activeFact, onCite, className }: GroundedTextProps) {
  const ctx = { facts, activeFact, onCite };
  const lines = text.split("\n");
  const blocks: ReactNode[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const t = line.trim();
    if (!t) {
      i++;
      continue;
    }
    if (t.startsWith("|")) {
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim().startsWith("|")) {
        const cells = lines[i]
          .trim()
          .replace(/^\||\|$/g, "")
          .split(/(?<!\\)\|/)
          .map((c) => c.trim().replace(/\\\|/g, "|"));
        if (!cells.every((c) => /^:?-{2,}:?$/.test(c))) rows.push(cells);
        i++;
      }
      const [head, ...body] = rows;
      blocks.push(
        <div key={`t${i}`} className="overflow-x-auto">
          <table className="w-full border border-border text-left font-mono text-[10.5px] tabular">
            <thead className="bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
              <tr>
                {(head || []).map((c, j) => (
                  <th key={j} className="border-b border-border px-2 py-1">
                    {inline(c, ctx, `th${i}-${j}`)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-border/50">
              {body.map((r, ri) => (
                <tr key={ri} className="hover:bg-muted/30">
                  {r.map((c, j) => (
                    <td key={j} className={cn("px-2 py-1 align-top", j < 2 ? "font-sans text-foreground" : "")}>
                      {c === "n/a" ? <span className="text-muted-foreground">n/a</span> : inline(c, ctx, `td${i}-${ri}-${j}`)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }
    const h = /^(#{1,4})\s+(.*)$/.exec(t);
    if (h) {
      blocks.push(
        <div
          key={`h${i}`}
          className="pt-1 font-mono text-[10.5px] font-semibold uppercase tracking-wider text-amber-600 dark:text-amber-400"
        >
          {inline(h[2], ctx, `h${i}`)}
        </div>
      );
      i++;
      continue;
    }
    if (/^[-*]\s+/.test(t)) {
      const items: string[] = [];
      while (i < lines.length && /^[-*]\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-*]\s+/, ""));
        i++;
      }
      blocks.push(
        <ul key={`u${i}`} className="space-y-0.5">
          {items.map((it, j) => (
            <li key={j} className="flex gap-1.5">
              <span className="text-amber-500">▸</span>
              <span>{inline(it, ctx, `li${i}-${j}`)}</span>
            </li>
          ))}
        </ul>
      );
      continue;
    }
    blocks.push(
      <p key={`p${i}`} className="leading-relaxed">
        {inline(t, ctx, `p${i}`)}
      </p>
    );
    i++;
  }
  return <div className={cn("space-y-1.5 text-xs text-foreground/90", className)}>{blocks}</div>;
}

/** Evidence list: every fact given to the model, with the cited ones highlighted. */
export function FactList({
  facts,
  cited,
  activeFact,
  onSelect,
  className,
}: {
  facts: AIFact[];
  cited?: Set<string>;
  activeFact?: string | null;
  onSelect?: (id: string) => void;
  className?: string;
}) {
  if (facts.length === 0) {
    return <div className="font-mono text-[10.5px] text-muted-foreground">No stored facts.</div>;
  }
  return (
    <div className={cn("divide-y divide-border/50 border border-border", className)}>
      {facts.map((f) => (
        <button
          key={f.id}
          type="button"
          id={`fact-${f.id}`}
          onClick={() => onSelect?.(f.id)}
          className={cn(
            "grid w-full cursor-pointer grid-cols-[34px_minmax(0,1fr)] gap-2 px-2 py-1 text-left text-[10.5px] hover:bg-muted/40",
            activeFact === f.id ? "bg-sky-500/15" : cited && !cited.has(f.id) ? "opacity-60" : ""
          )}
        >
          <span className="font-mono text-[9.5px] text-sky-600 dark:text-sky-400">{f.id}</span>
          <span className="min-w-0">
            <span className="text-muted-foreground">
              {f.subject.includes(".") && facts.some((x) => x.subject !== f.subject) ? `${f.subject.split(".")[0]} · ` : ""}
              {f.section} · {f.label}:{" "}
            </span>
            <span className="font-mono text-foreground">{f.value}</span>
            <span className="block truncate font-mono text-[9px] text-muted-foreground">
              {[f.source, f.asOf, f.page ? `page ${f.page}` : "", f.volatile ? "live" : ""].filter(Boolean).join(" · ")}
            </span>
          </span>
        </button>
      ))}
    </div>
  );
}
