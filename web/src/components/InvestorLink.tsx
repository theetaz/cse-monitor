import type { MouseEvent, ReactNode } from "react";
import { cn } from "@/lib/utils";

interface InvestorLinkProps {
  name: string;
  onNavigate?: (investorName: string) => void;
  className?: string;
  title?: string;
  children?: ReactNode;
}

/**
 * Semantic hyperlink to an individual CSE Shareholder / Investor Profile (`/?investor=<NAME>`).
 * Normal click navigates instantaneously; Cmd/Ctrl/Middle-click opens in a new browser tab.
 */
export function InvestorLink({
  name,
  onNavigate,
  className,
  title,
  children,
}: InvestorLinkProps) {
  const clean = name.trim();
  const href = `/?investor=${encodeURIComponent(clean)}`;

  const handleClick = (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) {
      return;
    }
    if (onNavigate) {
      e.preventDefault();
      e.stopPropagation();
      onNavigate(clean);
    }
  };

  return (
    <a
      href={href}
      onClick={handleClick}
      title={title || `Open ${clean} investor wealth & holdings profile`}
      className={cn(
        "hover:text-sky-500 dark:hover:text-sky-400 hover:underline underline-offset-2 transition-colors",
        className
      )}
    >
      {children ?? clean}
    </a>
  );
}
