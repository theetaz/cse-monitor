import { useEffect, useMemo, useRef, useState } from "react";
import { Keyboard, RotateCcw, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useWorkspace } from "@/hooks/useWorkspace";
import {
  comboFromEvent,
  comboProblem,
  diffFromDefaults,
  FIXED_SHORTCUTS,
  prettyCombo,
  SHORTCUT_ACTIONS,
  type ShortcutGroup,
} from "@/lib/workspace/shortcuts";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const GROUPS: ShortcutGroup[] = ["Navigation", "Stock", "Panes and layouts", "Actions"];

function groupLabel(g: ShortcutGroup): string {
  return t(({ Navigation: "shell.sc.group.nav", Stock: "shell.sc.group.stock", "Panes and layouts": "shell.sc.group.panes", Actions: "shell.sc.group.actions" } as const)[g]);
}

function Kbd({ combo, muted }: { combo: string; muted?: boolean }) {
  return (
    <kbd
      className={cn(
        "inline-block min-w-[2.25rem] whitespace-nowrap border border-border bg-secondary px-1.5 py-0.5 text-center font-mono text-[10.5px]",
        muted ? "text-muted-foreground" : "text-foreground"
      )}
    >
      {prettyCombo(combo)}
    </kbd>
  );
}

/** Read-only shortcut table (used in the help panel). */
export function ShortcutTable({ bindings }: { bindings: Record<string, string> }) {
  return (
    <div className="space-y-3">
      {GROUPS.map((g) => (
        <section key={g}>
          <h3 className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{groupLabel(g)}</h3>
          <table className="w-full text-[11.5px]">
            <tbody className="divide-y divide-border/60">
              {SHORTCUT_ACTIONS.filter((a) => a.group === g).map((a) => (
                <tr key={a.id}>
                  <td className="w-24 py-1 pr-3 align-top">
                    <Kbd combo={bindings[a.id] ?? ""} muted={!bindings[a.id]} />
                  </td>
                  <td className="py-1 text-muted-foreground">{a.label}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ))}
      <section>
        <h3 className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{t("shell.sc.builtIn")}</h3>
        <table className="w-full text-[11.5px]">
          <tbody className="divide-y divide-border/60">
            {FIXED_SHORTCUTS.map((f) => (
              <tr key={f.combo}>
                <td className="w-24 py-1 pr-3 align-top">
                  <Kbd combo={f.combo} />
                </td>
                <td className="py-1 text-muted-foreground">{f.label}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}

/** Keyboard shortcut overlay with remapping. */
export function ShortcutsOverlay() {
  const ws = useWorkspace();
  const open = ws.ui.shortcutsOpen;
  const close = () => ws.setUi({ shortcutsOpen: false });
  const [draft, setDraft] = useState<Record<string, string>>(ws.bindings);
  const [capturing, setCapturing] = useState<string | null>(null);
  const [problem, setProblem] = useState<{ id: string; text: string } | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const panel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (open) {
      setDraft(ws.bindings);
      setCapturing(null);
      setProblem(null);
      setStatus(null);
      panel.current?.focus();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const owner = useMemo(() => {
    const m = new Map<string, string>();
    for (const [id, c] of Object.entries(draft)) if (c) m.set(c, id);
    return m;
  }, [draft]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (capturing) {
        e.preventDefault();
        e.stopPropagation();
        if (e.key === "Escape") {
          setCapturing(null);
          return;
        }
        const combo = comboFromEvent(e);
        if (!combo) return;
        const why = comboProblem(combo);
        if (why) {
          setProblem({ id: capturing, text: t("shell.sc.problem", { combo: prettyCombo(combo), why: why }) });
          return;
        }
        const other = owner.get(combo);
        if (other && other !== capturing) {
          const label = SHORTCUT_ACTIONS.find((a) => a.id === other)?.label ?? other;
          setProblem({ id: capturing, text: t("shell.sc.used", { combo: prettyCombo(combo), label: label }) });
          return;
        }
        setDraft((d) => ({ ...d, [capturing]: combo }));
        setProblem(null);
        setCapturing(null);
        return;
      }
      if (e.key === "Escape") {
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, capturing, owner]);

  if (!open) return null;
  const changed = JSON.stringify(diffFromDefaults(draft)) !== JSON.stringify(diffFromDefaults(ws.bindings));

  const save = async () => {
    setSaving(true);
    setStatus(null);
    try {
      await ws.saveOverrides(diffFromDefaults(draft));
      setStatus(ws.personal ? t("shell.lay.savedAccount") : t("shell.sc.savedBrowser"));
    } catch (e) {
      setStatus(e instanceof Error ? e.message.replace(/^API \d+: /, "") : String(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-[80] flex items-start justify-center bg-black/40 p-2 pt-10 sm:p-6 sm:pt-16" onPointerDown={(e) => e.target === e.currentTarget && close()}>
      <div
        ref={panel}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={t("shell.sc.title")}
        className="terminal-modal flex max-h-[85vh] w-full max-w-3xl flex-col border border-border bg-popover shadow-2xl outline-none"
      >
        <div className="flex items-center justify-between border-b border-border px-3 py-2">
          <span className="inline-flex items-center gap-2 font-mono text-[11px] font-bold uppercase tracking-wider">
            <Keyboard className="h-3.5 w-3.5 text-primary" />{" "}{t("shell.sc.title")}</span>
          <button type="button" onClick={close} className="p-1 text-muted-foreground hover:text-foreground" aria-label={t("common.close")}>
            <X className="h-4 w-4" />
          </button>
        </div>
        <p className="border-b border-border px-3 py-1.5 text-[11px] text-muted-foreground">{t("shell.sc.hint")}</p>
        <div className="min-h-0 flex-1 gap-x-6 overflow-y-auto px-3 py-2 md:columns-2">
          {GROUPS.map((g) => (
            <section key={g} className="mb-3 break-inside-avoid">
              <h3 className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{groupLabel(g)}</h3>
              <ul className="divide-y divide-border/60">
                {SHORTCUT_ACTIONS.filter((a) => a.group === g).map((a) => {
                  const combo = draft[a.id] ?? "";
                  const isCap = capturing === a.id;
                  return (
                    <li key={a.id} className="py-1">
                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => {
                            setCapturing(isCap ? null : a.id);
                            setProblem(null);
                          }}
                          aria-label={t("shell.sc.change", { label: a.label, combo: prettyCombo(combo) })}
                          className={cn("shrink-0 outline-none focus-visible:ring-1 focus-visible:ring-primary", isCap && "animate-pulse")}
                        >
                          {isCap ? (
                            <kbd className="inline-block min-w-[2.25rem] border border-primary bg-primary/10 px-1.5 py-0.5 font-mono text-[10.5px] text-primary">{t("shell.sc.press")}</kbd>
                          ) : (
                            <Kbd combo={combo} muted={!combo} />
                          )}
                        </button>
                        <span className="min-w-0 flex-1 text-[11.5px] text-muted-foreground">{a.label}</span>
                        {combo !== a.defaultCombo && (
                          <button
                            type="button"
                            onClick={() => setDraft((d) => ({ ...d, [a.id]: a.defaultCombo }))}
                            title={t("shell.sc.resetTo", { combo: prettyCombo(a.defaultCombo) })}
                            className="p-0.5 text-muted-foreground hover:text-foreground"
                            aria-label={t("shell.sc.resetLabel", { label: a.label })}
                          >
                            <RotateCcw className="h-3 w-3" />
                          </button>
                        )}
                        {combo && isCap && (
                          <button type="button" onClick={() => { setDraft((d) => ({ ...d, [a.id]: "" })); setCapturing(null); }} className="text-[10.5px] text-muted-foreground hover:text-rose-500">{t("shell.sc.unbind")}</button>
                        )}
                      </div>
                      {problem?.id === a.id && <p className="mt-0.5 text-[10.5px] text-rose-500">{problem.text}</p>}
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
          <section className="mb-3 break-inside-avoid">
            <h3 className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{t("shell.sc.builtIn")}</h3>
            <ul className="divide-y divide-border/60">
              {FIXED_SHORTCUTS.map((f) => (
                <li key={f.combo} className="flex items-center gap-2 py-1">
                  <Kbd combo={f.combo} />
                  <span className="text-[11.5px] text-muted-foreground">{f.label}</span>
                </li>
              ))}
            </ul>
          </section>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border px-3 py-2">
          <span role="status" className="text-[11px] text-muted-foreground">
            {status ?? (ws.personal ? t("shell.sc.savedToAccount") : t("shell.sc.savedToBrowser"))}
          </span>
          <span className="flex items-center gap-1.5">
            <Button
              variant="outline"
              size="xs"
              onClick={() => setDraft(Object.fromEntries(SHORTCUT_ACTIONS.map((a) => [a.id, a.defaultCombo])))}
              className="h-6 rounded-[2px] text-[11px]"
            >{t("shell.sc.resetAll")}</Button>
            <Button size="xs" disabled={!changed || saving} onClick={() => void save()} className="h-6 rounded-[2px] text-[11px]">
              {saving ? t("common.saving") : t("shell.sc.save")}
            </Button>
          </span>
        </div>
      </div>
    </div>
  );
}
