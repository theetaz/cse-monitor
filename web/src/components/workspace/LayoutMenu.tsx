import { useEffect, useRef, useState } from "react";
import { ArrowDown, ArrowUp, Check, ExternalLink, LayoutTemplate, Pencil, Plus, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useWorkspace } from "@/hooks/useWorkspace";
import { prettyCombo } from "@/lib/workspace/shortcuts";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const MODULE_NAMES: Record<string, string> = {
  get chart() { return t("common.chart"); },
  get tape() { return t("shell.lay.mod.tape"); },
  get heatmap() { return t("dashboard.widget.heatmap"); },
  get geomap() { return t("shell.lay.mod.map"); },
  get profile() { return t("shell.lay.mod.profile"); },
  get investors() { return t("shell.lay.mod.investor"); },
  get pulse() { return t("markets.pulse.title"); },
  get wire() { return t("dashboard.widget.news"); },
  get insights() { return t("markets.views.insights"); },
};

function uniqueName(base: string, taken: string[]): string {
  if (!taken.includes(base)) return base;
  for (let i = 2; i < 100; i++) {
    const n = `${base} ${i}`;
    if (!taken.includes(n)) return n;
  }
  return `${base} ${Date.now()}`;
}

/** Top-bar layout switcher: saved layouts, role templates and pop-outs. */
export function LayoutMenu({ triggerClassName }: { triggerClassName?: string } = {}) {
  const ws = useWorkspace();
  const open = ws.ui.layoutMenuOpen;
  const setOpen = (v: boolean) => ws.setUi({ layoutMenuOpen: v, saveAsOpen: v ? ws.ui.saveAsOpen : false });
  const root = useRef<HTMLDivElement>(null);
  const nameInput = useRef<HTMLInputElement>(null);
  const [newName, setNewName] = useState("");
  const [editing, setEditing] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [confirmDelete, setConfirmDelete] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        setOpen(false);
      }
    };
    document.addEventListener("pointerdown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("keydown", onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  useEffect(() => {
    if (open && ws.ui.saveAsOpen) nameInput.current?.focus();
  }, [open, ws.ui.saveAsOpen]);

  const run = async (fn: () => Promise<void>, ok?: string) => {
    setBusy(true);
    setMsg(null);
    try {
      await fn();
      if (ok) setMsg(ok);
    } catch (e) {
      setMsg(e instanceof Error ? e.message.replace(/^API \d+: /, "") : String(e));
    } finally {
      setBusy(false);
    }
  };

  const names = ws.layouts.map((l) => l.name);
  const activeName = ws.active?.name ?? (ws.personal ? t("shell.lay.unsaved") : t("dashboard.thisBrowser"));
  const statusDot =
    ws.saveStatus === "error" ? "bg-rose-500" : ws.saveStatus === "pending" || ws.saveStatus === "saving" ? "bg-amber-500" : "bg-emerald-500";

  return (
    <div ref={root} className="relative">
      <Button
        variant="outline"
        size="xs"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        aria-haspopup="dialog"
        title={t("shell.lay.title", { combo: prettyCombo(ws.bindings["layout.menu"] ?? "") })}
        className={cn("h-5 max-w-[180px] gap-1 rounded-[2px] font-mono text-[10px] uppercase", triggerClassName)}
      >
        <LayoutTemplate className="h-2.5 w-2.5 shrink-0" />
        <span className="hidden truncate md:inline">{activeName}</span>
        <span className={cn("h-1.5 w-1.5 shrink-0 rounded-full", statusDot)} aria-hidden />
      </Button>
      {open && (
        <div
          role="dialog"
          aria-label={t("shell.lay.aria")}
          className="terminal-modal fixed inset-x-2 top-9 z-[70] max-h-[min(80vh,640px)] overflow-y-auto border border-border bg-popover text-[11.5px] shadow-xl sm:absolute sm:inset-x-auto sm:right-0 sm:top-full sm:mt-1 sm:w-[380px]"
        >
          <div className="flex items-center justify-between border-b border-border px-2.5 py-1.5">
            <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">{t("shell.lay.layouts")}</span>
            <span className="font-mono text-[10px] text-muted-foreground">
              {ws.personal
                ? ws.saveStatus === "saving" || ws.saveStatus === "pending"
                  ? t("common.saving")
                  : ws.saveStatus === "error"
                    ? t("shell.lay.notSaved")
                    : t("shell.lay.savedAccount")
                : t("shell.lay.keptBrowser")}
            </span>
          </div>

          {!ws.personal && (
            <p className="border-b border-border px-2.5 py-2 text-muted-foreground">{t("shell.lay.needSession")}</p>
          )}

          {ws.personal && (
            <ul className="divide-y divide-border/50" aria-label={t("shell.lay.saved")}>
              {ws.layouts.length === 0 && <li className="px-2.5 py-2 text-muted-foreground">{t("shell.lay.noSaved")}</li>}
              {ws.layouts.map((l, i) => {
                const isActive = l.id === ws.activeId;
                return (
                  <li key={l.id} className={cn("flex items-center gap-1.5 px-2.5 py-1.5", isActive && "bg-primary/[0.07]")}>
                    {editing === l.id ? (
                      <form
                        className="flex flex-1 items-center gap-1"
                        onSubmit={(e) => {
                          e.preventDefault();
                          void run(async () => {
                            await ws.rename(l.id, editName);
                            setEditing(null);
                          });
                        }}
                      >
                        <input
                          autoFocus
                          value={editName}
                          maxLength={40}
                          onChange={(e) => setEditName(e.target.value)}
                          aria-label={t("shell.lay.name")}
                          className="h-6 flex-1 border border-input bg-background px-1.5 text-[11.5px] outline-none focus:border-primary"
                        />
                        <button type="submit" disabled={busy} className="p-1 text-emerald-600 hover:text-emerald-500" aria-label={t("shell.lay.saveName")}>
                          <Check className="h-3.5 w-3.5" />
                        </button>
                        <button type="button" onClick={() => setEditing(null)} className="p-1 text-muted-foreground hover:text-foreground" aria-label={t("shell.lay.cancelRename")}>
                          <X className="h-3.5 w-3.5" />
                        </button>
                      </form>
                    ) : (
                      <>
                        <button
                          type="button"
                          onClick={() => {
                            void ws.switchTo(l.id);
                            setOpen(false);
                          }}
                          className="flex min-w-0 flex-1 items-center gap-2 text-left hover:text-primary"
                          aria-current={isActive ? "true" : undefined}
                        >
                          <span className="w-14 shrink-0 whitespace-nowrap font-mono text-[9.5px] text-muted-foreground">
                            {i < 9 ? prettyCombo(ws.bindings[`layout.${i + 1}`] ?? "") : ""}
                          </span>
                          <span className={cn("truncate", isActive && "font-semibold text-foreground")}>{l.name}</span>
                          {l.role && l.role !== "custom" && (
                            <span className="shrink-0 border border-border px-1 font-mono text-[9px] uppercase text-muted-foreground">{l.role}</span>
                          )}
                        </button>
                        {confirmDelete === l.id ? (
                          <span className="flex items-center gap-1">
                            <button
                              type="button"
                              disabled={busy}
                              onClick={() => void run(async () => {
                                await ws.remove(l.id);
                                setConfirmDelete(null);
                              })}
                              className="border border-rose-500/50 px-1.5 text-[10.5px] text-rose-600 hover:bg-rose-500/10"
                            >{t("alerts.delete")}</button>
                            <button type="button" onClick={() => setConfirmDelete(null)} className="px-1 text-[10.5px] text-muted-foreground">{t("portfolio.keep")}</button>
                          </span>
                        ) : (
                          <span className="flex shrink-0 items-center">
                            <button type="button" disabled={i === 0} onClick={() => void ws.move(l.id, -1)} className="p-1 text-muted-foreground enabled:hover:text-foreground disabled:opacity-30" aria-label={t("shell.lay.up", { name: l.name })}>
                              <ArrowUp className="h-3 w-3" />
                            </button>
                            <button type="button" disabled={i === ws.layouts.length - 1} onClick={() => void ws.move(l.id, 1)} className="p-1 text-muted-foreground enabled:hover:text-foreground disabled:opacity-30" aria-label={t("shell.lay.down", { name: l.name })}>
                              <ArrowDown className="h-3 w-3" />
                            </button>
                            <button
                              type="button"
                              onClick={() => {
                                setEditing(l.id);
                                setEditName(l.name);
                              }}
                              className="p-1 text-muted-foreground hover:text-foreground"
                              aria-label={t("shell.lay.rename", { name: l.name })}
                            >
                              <Pencil className="h-3 w-3" />
                            </button>
                            <button type="button" onClick={() => setConfirmDelete(l.id)} className="p-1 text-muted-foreground hover:text-rose-500" aria-label={t("shell.lay.delete", { name: l.name })}>
                              <Trash2 className="h-3 w-3" />
                            </button>
                          </span>
                        )}
                      </>
                    )}
                  </li>
                );
              })}
            </ul>
          )}

          {ws.personal && (
            <form
              className="flex items-center gap-1.5 border-t border-border px-2.5 py-2"
              onSubmit={(e) => {
                e.preventDefault();
                const n = newName.trim();
                if (!n) return;
                void run(async () => {
                  await ws.saveAs(n);
                  setNewName("");
                }, t("shell.lay.savedAs", { name: n }));
              }}
            >
              <input
                ref={nameInput}
                value={newName}
                maxLength={40}
                onChange={(e) => setNewName(e.target.value)}
                placeholder={t("shell.lay.saveAsPh")}
                aria-label={t("shell.lay.newName")}
                className="h-6 flex-1 border border-input bg-background px-1.5 text-[11.5px] outline-none focus:border-primary"
              />
              <Button type="submit" size="xs" disabled={busy || !newName.trim()} className="h-6 rounded-[2px] text-[10.5px]">
                <Plus className="h-3 w-3" />{" "}{t("common.save")}</Button>
            </form>
          )}

          <div className="border-t border-border px-2.5 py-2">
            <div className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{t("shell.lay.templates")}</div>
            {ws.templates.length === 0 && <p className="text-muted-foreground">{t("shell.lay.templatesNA")}</p>}
            <ul className="space-y-1">
              {ws.templates.map((tx) => (
                <li key={tx.role} className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="font-semibold text-foreground">{tx.name}</div>
                    <div className="text-[10.5px] text-muted-foreground">{tx.description}</div>
                  </div>
                  <Button
                    variant="outline"
                    size="xs"
                    disabled={busy}
                    onClick={() =>
                      void run(async () => {
                        await ws.createFromTemplate(tx.role, uniqueName(tx.name, names));
                        setOpen(false);
                      })
                    }
                    className="h-6 shrink-0 rounded-[2px] text-[10.5px]"
                  >
                    {ws.personal ? t("workflows.create") : t("common.apply")}
                  </Button>
                </li>
              ))}
            </ul>
          </div>

          {ws.state.popouts.length > 0 && (
            <div className="border-t border-border px-2.5 py-2">
              <div className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{t("shell.lay.popouts")}</div>
              <ul className="space-y-1">
                {ws.state.popouts.map((p, i) => (
                  <li key={`${p.module}-${i}`} className="flex items-center justify-between gap-2">
                    <span className="truncate">
                      {MODULE_NAMES[p.module] ?? p.module}
                      {p.symbol && <span className="ml-1 font-mono text-muted-foreground">{p.symbol}</span>}
                      <span className="ml-1 font-mono text-[9.5px] text-muted-foreground">{p.group === "OFF" ? t("shell.lay.free") : t("shell.popout.group", { group: p.group })}</span>
                    </span>
                    <span className="flex shrink-0 items-center gap-1">
                      <button type="button" onClick={() => ws.reopenPopout(p)} className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-[10.5px] hover:border-primary/60">
                        <ExternalLink className="h-3 w-3" />{" "}{t("common.open")}</button>
                      <button
                        type="button"
                        onClick={() => ws.update((s) => ({ ...s, popouts: s.popouts.filter((_, j) => j !== i) }))}
                        className="p-1 text-muted-foreground hover:text-rose-500"
                        aria-label={t("shell.lay.forgetPopout")}
                      >
                        <X className="h-3 w-3" />
                      </button>
                    </span>
                  </li>
                ))}
              </ul>
              <p className="mt-1 text-[10px] text-muted-foreground">{t("shell.lay.popoutHint")}</p>
            </div>
          )}

          {(msg || ws.error) && (
            <p role="status" className="border-t border-border px-2.5 py-1.5 text-[10.5px] text-muted-foreground">
              {msg ?? ws.error}
            </p>
          )}
        </div>
      )}
    </div>
  );
}
