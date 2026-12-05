import { useEffect, useRef, useState } from "react";
import { BellRing, X } from "lucide-react";
import { onAlert, type AlertNotice } from "@/lib/alertBus";
import { eventLabel } from "@/lib/api/alerts";
import { openAppLink } from "@/lib/pwa";
import { t } from "@/lib/i18n";

const MAX_VISIBLE = 4;
const AUTO_DISMISS_MS = 15_000;

/** In-app toasts for price alerts fired by the backend (alert_triggered SSE events): rules, topics and test sends. */
export function AlertToaster() {
  const [notices, setNotices] = useState<AlertNotice[]>([]);
  const timers = useRef(new Map<string, number>());

  const dismiss = (key: string) => {
    const tx = timers.current.get(key);
    if (tx) window.clearTimeout(tx);
    timers.current.delete(key);
    setNotices((prev) => prev.filter((n) => n.key !== key));
  };

  useEffect(() => {
    const timerMap = timers.current;
    const off = onAlert((notice) => {
      setNotices((prev) => {
        if (prev.some((n) => n.key === notice.key)) return prev;
        return [notice, ...prev].slice(0, MAX_VISIBLE);
      });
      const handle = window.setTimeout(() => dismiss(notice.key), AUTO_DISMISS_MS);
      timerMap.set(notice.key, handle);
    });
    return () => {
      off();
      timerMap.forEach((h) => window.clearTimeout(h));
      timerMap.clear();
    };
  }, []);

  return (
    <div
      aria-live="polite"
      role="status"
      className="pointer-events-none fixed bottom-3 right-3 z-[100] flex w-[min(22rem,calc(100vw-1.5rem))] flex-col gap-2"
    >
      {notices.map((n) => (
        <div
          key={n.key}
          className="pointer-events-auto border border-amber-500/50 bg-card p-2.5 font-mono text-[11px] shadow-xl"
        >
          <div className="flex items-start gap-2">
            <BellRing className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5 text-[10px] uppercase tracking-wider text-amber-600 dark:text-amber-400">
                <span className="font-semibold">{eventLabel(n)}</span>
                <span className="truncate text-muted-foreground">{n.symbol}</span>
              </div>
              {n.title && n.title !== n.message && (
                <button
                  type="button"
                  disabled={!n.link}
                  onClick={() => {
                    if (n.link) openAppLink(n.link);
                    dismiss(n.key);
                  }}
                  className="mt-0.5 block text-left font-semibold text-foreground enabled:cursor-pointer enabled:hover:text-primary"
                >
                  {n.title}
                </button>
              )}
              <div className="mt-0.5 break-words text-foreground/85">{n.message}</div>
              {n.name && <div className="truncate text-[10px] text-muted-foreground">{n.name}</div>}
              {n.note && <div className="mt-0.5 break-words text-[10px] text-muted-foreground">{n.note}</div>}
            </div>
            <button
              type="button"
              onClick={() => dismiss(n.key)}
              className="shrink-0 cursor-pointer text-muted-foreground hover:text-foreground"
              aria-label={t("shell.toast.dismiss")}
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        </div>
      ))}
    </div>
  );
}
