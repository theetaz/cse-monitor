import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check, Copy, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

interface ContextModalProps {
  open: boolean;
  symbol?: string;
  onClose: () => void;
}

export function ContextModal({ open, symbol, onClose }: ContextModalProps) {
  const [format, setFormat] = useState<"md" | "json">("md");
  const [copied, setCopied] = useState(false);

  const ctxQuery = useQuery({
    queryKey: ["llm-context", format, symbol],
    queryFn: () => api.contextText(format, symbol),
    enabled: open,
  });

  if (!open) return null;

  const handleCopy = async () => {
    if (!ctxQuery.data) return;
    await navigator.clipboard?.writeText(ctxQuery.data);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/65 pt-[9vh] backdrop-blur-xs px-3"
      onClick={onClose}
    >
      <div
        className="terminal-modal w-full max-w-2xl overflow-hidden rounded-[2px] border border-input bg-popover shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3.5 py-2.5">
          <div className="flex items-center gap-2">
            <Badge variant="sky">/api/v1/context</Badge>
            <span className="text-xs font-semibold">{t("shell.ctx.title")}</span>
          </div>
          <div className="flex items-center gap-1.5">
            <div className="inline-flex rounded-md border border-border bg-background p-0.5">
              {(["md", "json"] as const).map((f) => (
                <button
                  key={f}
                  type="button"
                  onClick={() => setFormat(f)}
                  className={cn(
                    "rounded px-2 py-0.5 font-mono text-[11px] uppercase cursor-pointer",
                    format === f ? "bg-secondary text-foreground" : "text-muted-foreground"
                  )}
                >
                  {f}
                </button>
              ))}
            </div>
            <Button variant="default" size="xs" onClick={handleCopy} className="min-w-[70px]">
              {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
              {copied ? t("calendar.copied") : t("calendar.copy")}
            </Button>
            <Button variant="ghost" size="icon" className="h-6 w-6" onClick={onClose}>
              <X className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>
        <pre className="max-h-[420px] overflow-auto bg-background p-3.5 font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-words">
          {ctxQuery.isLoading ? t("shell.ctx.generating") : ctxQuery.data}
        </pre>
      </div>
    </div>
  );
}
