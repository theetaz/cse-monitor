import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, Globe2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { extrasApi, type BoardGroup, type BoardItem, type DataGap } from "@/lib/api/extras";
import { deltaTone, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { MiniLine, fmtValue, unitLabel } from "./worldFormat";

function ItemRow({ it }: { it: BoardItem }) {
  const title = [
    it.label,
    it.note,
    `Source: ${it.source}`,
    it.asOf ? `As of ${it.asOf} (${it.asOfBasis})` : "",
    it.prevAsOf ? `Change against ${it.prevAsOf}` : "",
    it.extra?.buy != null && it.extra?.sell != null ? `TT buying ${it.extra.buy} · selling ${it.extra.sell}` : "",
    it.reason ? `n/a: ${it.reason}` : "",
  ]
    .filter(Boolean)
    .join("\n");
  return (
    <tr className="border-b border-border/50 last:border-0 hover:bg-accent/40" title={title}>
      <td className="py-1 pr-2">
        <div className="flex items-center gap-1">
          <span className="truncate text-[11.5px] font-medium">{it.label}</span>
          {it.derived && <Badge variant="outline">derived</Badge>}
          {it.frequency !== "daily" && <Badge variant="outline">{it.frequency}</Badge>}
          {it.stale && <Badge variant="negative">stale</Badge>}
        </div>
      </td>
      <td className="py-1 pr-2 text-right font-mono text-[11.5px] tabular">
        {fmtValue(it.value, it.unit)}
        <span className="ml-1 text-[9.5px] text-muted-foreground">{unitLabel(it.unit)}</span>
      </td>
      <td className={cn("py-1 pr-2 text-right font-mono text-[11px] tabular", deltaTone(it.changePct))}>
        {it.changePct != null ? `${fmtSign(it.changePct)}%` : "n/a"}
      </td>
      <td className="hidden py-1 pr-2 text-center sm:table-cell">
        <MiniLine points={it.spark} />
      </td>
      <td className="py-1 text-right font-mono text-[10px] text-muted-foreground">
        {it.sourceUrl ? (
          <a href={it.sourceUrl} target="_blank" rel="noopener noreferrer" className="hover:text-foreground">
            {it.asOf ?? "n/a"}
          </a>
        ) : (
          (it.asOf ?? "n/a")
        )}
      </td>
    </tr>
  );
}

function GroupTable({ groups }: { groups: BoardGroup[] }) {
  return (
    <table className="w-full border-collapse">
      {groups.map((g) => (
        <tbody key={g.id}>
          <tr>
            <th colSpan={5} className="pb-1 pt-2 text-left font-mono text-[9.5px] font-semibold uppercase tracking-wider text-primary first:pt-0">
              {g.title}
            </th>
          </tr>
          {g.items.map((it) => (
            <ItemRow key={it.id} it={it} />
          ))}
        </tbody>
      ))}
    </table>
  );
}

export function GapsList({ gaps, title = "Not shown: no lawful machine-readable source" }: { gaps: DataGap[]; title?: string }) {
  const [open, setOpen] = useState(false);
  if (gaps.length === 0) return null;
  return (
    <div className="border-t border-border px-3 py-1.5">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-1 font-mono text-[10px] text-muted-foreground hover:text-foreground"
        aria-expanded={open}
      >
        {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        {title} ({gaps.length})
      </button>
      {open && (
        <ul className="mt-1 space-y-1 text-[11px] text-muted-foreground">
          {gaps.map((g) => (
            <li key={g.item}>
              <span className="font-medium text-foreground">{g.item}</span>: {g.reason}
              {g.checked?.length ? <span className="text-[10px]"> (checked: {g.checked.join(", ")})</span> : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** World indices, rupee FX crosses, regional markets and commodities (MA11). */
export function WorldMarketsPanel() {
  const q = useQuery({ queryKey: ["world-board"], queryFn: extrasApi.worldBoard, staleTime: 15 * 60_000 });
  const groups = q.data?.groups ?? [];
  const fx = groups.filter((g) => g.id === "fx");
  const rest = groups.filter((g) => g.id !== "fx");
  const empty = groups.every((g) => g.items.every((it) => it.value == null));

  return (
    <Card className="overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-2">
        <div className="flex items-center gap-2">
          <Globe2 className="h-4 w-4 text-sky-500" />
          <h3 className="text-[13px] font-semibold">World markets and rupee FX</h3>
          <Badge variant="sky">CBSL · FRED · World Bank</Badge>
        </div>
        <span className="text-[10.5px] text-muted-foreground">{q.data?.note ?? "End-of-day reference values, not live quotes."}</span>
      </div>
      {q.isLoading ? (
        <div className="grid grid-cols-1 gap-3 p-3 xl:grid-cols-2">
          <Skeleton className="h-64 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      ) : q.isError ? (
        <div className="p-3 text-xs text-rose-500">World board unavailable: {(q.error as Error).message}</div>
      ) : empty ? (
        <div className="p-3 text-xs text-muted-foreground">
          No world market series stored yet. The world-fx and world-commodities jobs fill them (or run <code>backfill world</code>).
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-x-6 gap-y-2 p-3 xl:grid-cols-2">
          <GroupTable groups={fx} />
          <GroupTable groups={rest} />
        </div>
      )}
      <GapsList gaps={q.data?.gaps ?? []} />
    </Card>
  );
}
