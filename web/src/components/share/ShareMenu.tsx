import { useCallback, useEffect, useState } from "react";
import { Check, Copy, Share2 } from "lucide-react";
import { Popover } from "@/components/watchlist/Popover";
import { SHARE_TARGETS, copyText, shareHref } from "@/lib/share";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

export interface ShareLink {
  url: string;
  text: string;
}

/**
 * Share button with WhatsApp, X, Telegram and LinkedIn share links and a
 * copy-link action. `resolve` builds the link when the menu opens, so it can
 * pick the public page when the deployment serves one.
 */
export function ShareMenu({
  resolve,
  label = t("share.share"),
  title = t("share.share"),
  className,
  align = "right",
}: {
  resolve: () => ShareLink | Promise<ShareLink>;
  label?: string;
  title?: string;
  className?: string;
  align?: "left" | "right";
}) {
  const [open, setOpen] = useState(false);
  const [link, setLink] = useState<ShareLink | null>(null);
  const [copied, setCopied] = useState<"" | "ok" | "fail">("");
  const close = useCallback(() => setOpen(false), []);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setCopied("");
    void Promise.resolve(resolve()).then((l) => {
      if (alive) setLink(l);
    });
    return () => {
      alive = false;
    };
    // resolve is recreated on each render by callers; only re-run on open.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  return (
    <div className={cn("relative inline-flex", className)}>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        title={title}
        aria-haspopup="dialog"
        aria-expanded={open}
        className="inline-flex items-center gap-1 border border-border p-1.5 text-muted-foreground transition-colors hover:text-foreground"
      >
        <Share2 className="h-3.5 w-3.5" />
        {label && <span className="hidden font-mono text-[10px] sm:inline">{label}</span>}
      </button>
      <Popover open={open} onClose={close} align={align} className="w-56 p-1.5">
        <div className="px-1.5 pb-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">{title}</div>
        {!link ? (
          <div className="px-1.5 py-1 text-[11px] text-muted-foreground">{t("share.preparing")}</div>
        ) : (
          <>
            <div className="mb-1 truncate px-1.5 font-mono text-[10px] text-muted-foreground" title={link.url}>
              {link.url.replace(/^https?:\/\//, "")}
            </div>
            {SHARE_TARGETS.map((tx) => (
              <a
                key={tx.id}
                href={shareHref(tx.id, link.url, link.text)}
                target="_blank"
                rel="noopener noreferrer"
                onClick={close}
                className="block px-1.5 py-1 text-[12px] hover:bg-accent"
              >
                {tx.label}
              </a>
            ))}
            <button
              type="button"
              onClick={async () => setCopied((await copyText(link.url)) ? "ok" : "fail")}
              className="flex w-full items-center gap-1.5 px-1.5 py-1 text-left text-[12px] hover:bg-accent"
            >
              {copied === "ok" ? <Check className="h-3 w-3 text-emerald-500" /> : <Copy className="h-3 w-3" />}
              {copied === "ok" ? t("share.copied") : copied === "fail" ? t("share.copyFailed") : t("share.copy")}
            </button>
          </>
        )}
      </Popover>
    </div>
  );
}
