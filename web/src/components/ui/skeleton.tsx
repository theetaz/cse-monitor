import { cn } from "@/lib/utils";

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn("terminal-shimmer rounded-[2px]", className)} />;
}

export function TopProgressBar({ active }: { active: boolean }) {
  return <div className="terminal-progress shrink-0" data-active={active ? "true" : "false"} />;
}
