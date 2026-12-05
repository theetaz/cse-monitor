import { useMemo, useState } from "react";
import { RotateCcw } from "lucide-react";
import { dcfValue, type DCFScenario, type DCFView } from "@/lib/api/financials";
import { Badge } from "@/components/ui/badge";
import { fmtCompact, fmtNum } from "@/lib/format";
import { Panel, SegmentedControl, changeTone, fmtChange } from "./shared";
import { t } from "@/lib/i18n";

interface ScenarioInput {
  name: DCFScenario["name"];
  growth: string;
  terminal: string;
  spread: string; // added to risk-free + equity risk premium
  years: string;
}

function initial(dcf: DCFView): { rf: string; erp: string; scenarios: ScenarioInput[] } {
  const rf = dcf.riskFree.pct;
  const base = (rf ?? 0) + dcf.equityRiskPremiumPct;
  return {
    rf: rf !== null ? String(rf) : "",
    erp: String(dcf.equityRiskPremiumPct),
    scenarios: dcf.scenarios.map((s) => ({
      name: s.name,
      growth: String(s.growthPct),
      terminal: String(s.terminalGrowthPct),
      spread: rf !== null ? String(Number((s.discountPct - base).toFixed(2))) : s.name === "bear" ? "2" : s.name === "bull" ? "-1" : "0",
      years: String(s.years),
    })),
  };
}

const num = (s: string) => (s.trim() === "" ? NaN : Number(s));

/**
 * Bear / base / bull DCF with editable assumptions. Defaults come from the backend; every edit is
 * recomputed here with the same formula (lib/api/financials.ts dcfValue).
 */
export function DCFCalculator({ dcf }: { dcf: DCFView }) {
  const hasFCF = dcf.fcf !== null && dcf.fcf > 0;
  const hasEarnings = dcf.earnings !== null && dcf.earnings > 0;
  const [baseKind, setBaseKind] = useState<"fcf" | "earnings">(dcf.baseKind === "fcf" ? "fcf" : "earnings");
  const [state, setState] = useState(() => initial(dcf));
  const [shares, setShares] = useState(dcf.shares > 0 ? String(dcf.shares) : "");

  const base = baseKind === "fcf" ? dcf.fcf : dcf.earnings;
  const rf = num(state.rf);
  const erp = num(state.erp);

  const results = useMemo(
    () =>
      state.scenarios.map((s) => {
        const discount = rf + erp + num(s.spread);
        if (base === null || !(base > 0)) return { discount, error: t("financials.dcf.noBase") };
        if (Number.isNaN(discount)) return { discount, error: t("financials.dcf.enterRf") };
        const r = dcfValue(base, num(shares), num(s.growth), num(s.terminal), discount, Math.round(num(s.years)));
        if ("error" in r) return { discount, error: r.error };
        const upside = dcf.price > 0 ? ((r.perShare - dcf.price) / dcf.price) * 100 : null;
        return { discount, ...r, upside };
      }),
    [state, rf, erp, base, shares, dcf.price],
  );

  const edit = (i: number, field: keyof ScenarioInput, value: string) =>
    setState((st) => ({ ...st, scenarios: st.scenarios.map((s, j) => (j === i ? { ...s, [field]: value } : s)) }));

  const reset = () => {
    setState(initial(dcf));
    setShares(dcf.shares > 0 ? String(dcf.shares) : "");
    setBaseKind(dcf.baseKind === "fcf" ? "fcf" : "earnings");
  };

  return (
    <Panel
      title={t("financials.dcf.title")}
      right={
        <div className="flex items-center gap-1.5">
          <Badge variant="outline">{dcf.label}</Badge>
          <button
            type="button"
            onClick={reset}
            className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground hover:text-foreground"
          >
            <RotateCcw className="h-3 w-3" /> defaults
          </button>
        </div>
      }
    >
      <div className="grid grid-cols-1 gap-3 @4xl:grid-cols-5">
        <div className="space-y-2 @4xl:col-span-2">
          <div>
            <div className="mb-1 flex items-center justify-between font-mono text-[9.5px] uppercase text-muted-foreground">
              <span>{t("financials.dcf.baseCf")}</span>
              {/* Banks and insurers are valued on earnings only (the backend chose it despite a parsed FCF). */}
              {dcf.baseKind === "fcf" && hasFCF && hasEarnings && (
                <SegmentedControl<"fcf" | "earnings">
                  value={baseKind}
                  onChange={setBaseKind}
                  options={[
                    { id: "fcf", label: t("financials.metric.fcf") },
                    { id: "earnings", label: t("financials.dcf.earnings") },
                  ]}
                />
              )}
            </div>
            <div className="font-mono text-lg font-bold text-foreground">
              {base !== null ? `LKR ${fmtCompact(base)}` : "n/a"}
            </div>
            <div className="font-mono text-[10px] text-muted-foreground">
              {baseKind === "fcf" ? t("financials.dcf.fcfBasis") : t("financials.dcf.earnBasis")}
              {dcf.baseBasis && baseKind === dcf.baseKind ? ` · ${dcf.baseBasis}` : ""}
            </div>
            {dcf.fallbackReason && baseKind === "earnings" && (
              <div className="mt-1 border-l-2 border-amber-500 pl-1.5 font-mono text-[10px] text-amber-600 dark:text-amber-400">
                {dcf.fallbackReason}
              </div>
            )}
          </div>
          <div className="grid grid-cols-3 gap-2">
            <Field label={t("financials.dcf.rf")} value={state.rf} onChange={(x) => setState((st) => ({ ...st, rf: x }))} title={dcf.riskFree.basis} />
            <Field label={t("financials.dcf.erp")} value={state.erp} onChange={(x) => setState((st) => ({ ...st, erp: x }))} title={dcf.erpBasis} />
            <Field label={t("investors.col.shares")} value={shares} onChange={setShares} title={t("financials.dcf.sharesTitle")} />
          </div>
          <div className="font-mono text-[10px] text-muted-foreground">
            {dcf.riskFree.asOf
              ? t("financials.dcf.rfAsOf", { source: dcf.riskFree.label ?? "CBSL", date: dcf.riskFree.asOf })
              : t("financials.dcf.rfSource", { source: dcf.riskFree.label ?? "CBSL" })}{" "}
            {t("financials.dcf.erpNote")} {t("financials.dcf.defaultGrowth", { pct: fmtNum(dcf.growth.pct, 2), basis: dcf.growth.basis })}
          </div>
          <p className="font-mono text-[10px] text-muted-foreground">{dcf.formula}</p>
          {(dcf.reasons ?? []).map((r) => (
            <div key={r} className="font-mono text-[10px] text-rose-500">
              {r}
            </div>
          ))}
        </div>

        <div className="overflow-x-auto @4xl:col-span-3">
          <table className="w-full min-w-[420px] text-right font-mono text-[11px] tabular">
            <thead className="border-b border-border text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="py-1 pr-2 text-left">{t("financials.dcf.assumption")}</th>
                {state.scenarios.map((s) => (
                  <th key={s.name} className="px-2 py-1">
                    {s.name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              <InputRow label={t("financials.dcf.growth")} field="growth" state={state.scenarios} onEdit={edit} />
              <InputRow label={t("financials.dcf.years")} field="years" state={state.scenarios} onEdit={edit} />
              <InputRow label={t("financials.dcf.terminal")} field="terminal" state={state.scenarios} onEdit={edit} />
              <InputRow label={t("financials.dcf.spread")} field="spread" state={state.scenarios} onEdit={edit} />
              <tr className="border-b border-border/30">
                <td className="py-1 pr-2 text-left font-sans text-muted-foreground">{t("financials.dcf.discount")}</td>
                {results.map((r, i) => (
                  <td key={i} className="px-2 py-1">
                    {Number.isNaN(r.discount) ? "n/a" : `${fmtNum(r.discount, 2)}%`}
                  </td>
                ))}
              </tr>
              <tr className="border-b border-border/30">
                <td className="py-1 pr-2 text-left font-sans text-muted-foreground">{t("financials.dcf.pvYears")}</td>
                {results.map((r, i) => (
                  <td key={i} className="px-2 py-1 text-muted-foreground">
                    {"pvExplicit" in r ? fmtCompact(r.pvExplicit) : "—"}
                  </td>
                ))}
              </tr>
              <tr className="border-b border-border/30">
                <td className="py-1 pr-2 text-left font-sans text-muted-foreground">{t("financials.dcf.pvTerminal")}</td>
                {results.map((r, i) => (
                  <td key={i} className="px-2 py-1 text-muted-foreground">
                    {"pvTerminal" in r ? fmtCompact(r.pvTerminal) : "—"}
                  </td>
                ))}
              </tr>
              <tr className="border-b border-border/30 bg-muted/20">
                <td className="py-1.5 pr-2 text-left font-sans font-semibold text-foreground">{t("financials.dcf.perShare")}</td>
                {results.map((r, i) => (
                  <td key={i} className="px-2 py-1.5 text-sm font-bold text-foreground" title={"error" in r ? r.error : undefined}>
                    {"perShare" in r ? fmtNum(r.perShare, 2) : <span className="text-[10px] font-normal text-rose-500">{r.error}</span>}
                  </td>
                ))}
              </tr>
              <tr>
                <td className="py-1 pr-2 text-left font-sans text-muted-foreground">{t("financials.dcf.vsPrice", { price: dcf.price > 0 ? fmtNum(dcf.price, 2) : "n/a" })}</td>
                {results.map((r, i) => {
                  const u = "upside" in r ? r.upside : null;
                  return (
                    <td key={i} className={`px-2 py-1 ${changeTone(u)}`}>
                      {u === null || u === undefined ? "—" : fmtChange(u)}
                    </td>
                  );
                })}
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </Panel>
  );
}

function Field({ label, value, onChange, title }: { label: string; value: string; onChange: (v: string) => void; title?: string }) {
  return (
    <label className="block" title={title}>
      <span className="font-mono text-[9.5px] uppercase text-muted-foreground">{label}</span>
      <input
        type="number"
        step="any"
        inputMode="decimal"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="mt-0.5 w-full border border-border bg-background px-1.5 py-0.5 text-right font-mono text-[11px] text-foreground focus:border-amber-500 focus:outline-none"
      />
    </label>
  );
}

function InputRow({
  label,
  field,
  state,
  onEdit,
}: {
  label: string;
  field: keyof ScenarioInput;
  state: ScenarioInput[];
  onEdit: (i: number, field: keyof ScenarioInput, value: string) => void;
}) {
  return (
    <tr className="border-b border-border/30">
      <td className="py-1 pr-2 text-left font-sans text-muted-foreground">{label}</td>
      {state.map((s, i) => (
        <td key={s.name} className="px-2 py-0.5">
          <input
            type="number"
            step="any"
            inputMode="decimal"
            value={s[field]}
            onChange={(e) => onEdit(i, field, e.target.value)}
            className="w-20 border border-border bg-background px-1.5 py-0.5 text-right font-mono text-[11px] text-foreground focus:border-amber-500 focus:outline-none"
          />
        </td>
      ))}
    </tr>
  );
}
