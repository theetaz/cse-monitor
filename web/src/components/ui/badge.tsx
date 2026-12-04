import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded-[2px] px-1.5 py-[1px] font-mono text-[10px] font-semibold uppercase tracking-wide border whitespace-nowrap",
  {
    variants: {
      variant: {
        default: "bg-secondary text-secondary-foreground border-border",
        amber: "bg-primary/15 text-primary border-primary/40",
        sky: "bg-cyan-500/12 text-cyan-700 dark:text-cyan-400 border-cyan-500/35",
        positive:
          "bg-emerald-500/15 text-emerald-700 dark:text-emerald-400 border-emerald-500/35",
        negative: "bg-rose-500/15 text-rose-700 dark:text-rose-400 border-rose-500/35",
        outline: "border-input text-muted-foreground",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  }
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
