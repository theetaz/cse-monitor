import { useEffect, useRef, useState, type ReactNode } from "react";
import { cn } from "@/lib/utils";

/** Small click-to-open panel anchored under a toolbar button. */
export function Dropdown({
  label,
  title,
  active,
  align = "left",
  width = 280,
  children,
}: {
  label: ReactNode;
  title?: string;
  active?: boolean;
  align?: "left" | "right";
  width?: number;
  children: (close: () => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement | null>(null);
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey, true);
    };
  }, [open]);
  return (
    <div ref={ref} className="relative">
      <ToolButton active={active || open} title={title} onClick={() => setOpen((o) => !o)}>
        {label}
      </ToolButton>
      {open && (
        <div
          className={cn(
            "absolute top-full z-40 mt-1 max-h-[70vh] overflow-auto border border-border bg-card shadow-lg",
            align === "right" ? "right-0" : "left-0"
          )}
          style={{ width }}
        >
          {children(() => setOpen(false))}
        </div>
      )}
    </div>
  );
}

export function ToolButton({
  active,
  disabled,
  title,
  onClick,
  children,
  className,
}: {
  active?: boolean;
  disabled?: boolean;
  title?: string;
  onClick?: () => void;
  children: ReactNode;
  className?: string;
}) {
  return (
    <button
      type="button"
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={cn(
        "inline-flex h-6 items-center gap-1 border px-1.5 font-mono text-[10.5px] transition-colors disabled:cursor-not-allowed disabled:opacity-40",
        active
          ? "border-amber-500/50 bg-amber-500/15 text-amber-600 dark:text-amber-400"
          : "border-border bg-background/60 text-muted-foreground hover:bg-muted hover:text-foreground",
        className
      )}
    >
      {children}
    </button>
  );
}
