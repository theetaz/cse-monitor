import type { FinancialsView } from "@/lib/api/financials";
import { Badge } from "@/components/ui/badge";
import { fmtCompact, fmtNum } from "@/lib/format";
import { NA, Panel, fmtValue } from "./shared";

const SET_LABEL: Record<string, string> = {
  corporate: "Corporate ratio set",
  bank: "Bank ratio set",
  insurer: "Insurer ratio set",
};

export function RatiosSection({ view }: { view: FinancialsView }) {
  const m = view.market;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2 font-mono text-[10px] text-muted-foreground">
        <Badge variant="amber">{SET_LABEL[view.ratioSet] ?? view.ratioSet}</Badge>
        <span>chosen by {view.ratioBasis}</span>
        <span>·</span>
        <span title={m.priceAsOf ? `last trade ${m.priceAsOf}` : undefined}>
          price {m.price !== null ? fmtNum(m.price, 2) : "n/a"}
        </span>
        <span title={m.sharesBasis}>· shares {m.sharesInIssue !== null ? fmtCompact(m.sharesInIssue) : "n/a"}</span>
        <span title={m.marketCapBasis}>· mkt cap {m.marketCap !== null ? fmtCompact(m.marketCap) : "n/a"}</span>
        <span title={m.dpsBasis}>· TTM DPS {m.dpsTtm !== null ? fmtNum(m.dpsTtm, 2) : "n/a"}</span>
        {!m.ordinaryLine && <Badge variant="negative">not an ordinary share line: no multiples</Badge>}
      </div>
      <div className="columns-1 gap-2 @xl:columns-2 @5xl:columns-3">
        {view.ratios.map((g) => (
          <Panel key={g.key} title={g.label} className="mb-2 break-inside-avoid">
            <table className="w-full font-mono text-[11px] tabular">
              <tbody>
                {g.ratios.map((r) => (
                  <tr key={r.key} className="border-b border-border/30 last:border-0 hover:bg-muted/30">
                    <td className="py-1 pr-2 font-sans text-[11px] text-muted-foreground" title={r.formula}>
                      {r.label}
                    </td>
                    <td className="py-1 text-right" title={[r.formula, r.note].filter(Boolean).join("\n")}>
                      {r.value === null ? (
                        <NA reason={r.reason} />
                      ) : (
                        <span className={r.note ? "text-muted-foreground" : "text-foreground"}>
                          {fmtValue(r.value, r.unit)}
                          {(r.flagged || r.note) && <span className="ml-0.5 text-amber-500">*</span>}
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Panel>
        ))}
      </div>
      <p className="font-mono text-[10px] text-muted-foreground">
        Flows are trailing twelve months at the latest quarter; balances at that quarter end, averaged with a year earlier
        where both are parsed. Hover a ratio for its formula, or an n/a for the missing input. * = a caveat or an input
        flagged for review.
      </p>
    </div>
  );
}
