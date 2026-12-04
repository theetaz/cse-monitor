import type { MouseEvent, ReactNode } from "react";
import { cn } from "@/lib/utils";

interface TickerLinkProps {
  symbol: string;
  onNavigate?: (symbol: string) => void;
  className?: string;
  title?: string;
  children?: ReactNode;
}

/**
 * Semantic hyperlink to a CSE stock's 3-pane Profile Workstation (`/?stock=<SYMBOL>`).
 * Normal click performs instant SPA navigation; Cmd/Ctrl/Middle-click opens in a new browser tab.
 */
export function TickerLink({
  symbol,
  onNavigate,
  className,
  title,
  children,
}: TickerLinkProps) {
  const normalized = symbol.toUpperCase().trim();
  const href = `/?stock=${encodeURIComponent(normalized)}`;

  const handleClick = (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) {
      return;
    }
    if (onNavigate) {
      e.preventDefault();
      e.stopPropagation();
      onNavigate(normalized);
    }
  };

  return (
    <a
      href={href}
      onClick={handleClick}
      title={title || `Open ${normalized} 3-pane profile (Cmd+Click for new tab)`}
      className={cn(
        "hover:text-amber-600 dark:hover:text-amber-400 hover:underline underline-offset-2 transition-colors",
        className
      )}
    >
      {children ?? normalized}
    </a>
  );
}
