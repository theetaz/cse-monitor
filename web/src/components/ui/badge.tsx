import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10.5px] font-medium border whitespace-nowrap",
  {
    variants: {
      variant: {
        default: "bg-secondary text-secondary-foreground border-border",
        amber:
          "bg-amber-500/12 text-amber-700 dark:text-amber-400 border-amber-500/30 font-mono font-semibold tracking-wide",
        sky: "bg-sky-500/12 text-sky-700 dark:text-sky-300 border-sky-500/30 font-mono font-semibold tracking-wide",
        positive:
          "bg-emerald-500/12 text-emerald-700 dark:text-emerald-400 border-emerald-500/30 font-mono font-semibold",
        negative:
          "bg-rose-500/12 text-rose-700 dark:text-rose-400 border-rose-500/30 font-mono font-semibold",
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
