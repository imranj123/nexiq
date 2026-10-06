import type { LucideIcon } from "lucide-react";
import { TrendingDown, TrendingUp } from "lucide-react";
import { createContext, useContext, type ReactNode } from "react";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

export type StatTone = "default" | "success" | "warning" | "destructive";

const tones: Record<StatTone, string> = {
  default: "bg-primary/12 text-primary",
  success: "bg-success/15 text-success",
  warning: "bg-warning/18 text-warning",
  destructive: "bg-destructive/15 text-destructive",
};

/** Set inside a StatGroup: the group draws the surface, the stats share it. */
const InGroup = createContext(false);

/**
 * Stats that belong together on one surface, divided by hairlines (the gaps
 * show the border colour through), the way Apple groups related numbers.
 * Pass the columns: `className="sm:grid-cols-3"`.
 */
export function StatGroup({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <InGroup.Provider value={true}>
      <div
        className={cn(
          "grid gap-px overflow-hidden rounded-2xl border bg-border shadow-xs",
          className,
        )}
      >
        {children}
      </div>
    </InGroup.Provider>
  );
}

/**
 * A headline number: a quiet label with a tinted icon, the number large,
 * and a caption. A tone colours the icon where the number means good or
 * bad (online, offline), never just for decoration.
 */
export function StatCard({
  label,
  value,
  hint,
  icon: Icon,
  tone = "default",
  trend,
  loading,
  className,
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  icon?: LucideIcon;
  tone?: StatTone;
  /** Change in percent; positive is shown as good unless invert is set. */
  trend?: { pct: number; invert?: boolean } | null;
  loading?: boolean;
  className?: string;
}) {
  const grouped = useContext(InGroup);
  const up = (trend?.pct ?? 0) >= 0;
  const good = trend?.invert ? !up : up;
  const body = (
    <>
      <div className="flex items-center gap-2.5 text-sm font-medium text-muted-foreground">
        {Icon && (
          <span
            className={cn(
              "flex size-7 shrink-0 items-center justify-center rounded-lg",
              tones[tone],
            )}
          >
            <Icon className="size-4" aria-hidden="true" />
          </span>
        )}
        <span>{label}</span>
      </div>
      {loading ? (
        <Skeleton className="h-9 w-20" />
      ) : (
        <div className="flex flex-wrap items-baseline gap-2">
          <span className="text-display tabular-nums">{value}</span>
          {trend && Number.isFinite(trend.pct) && (
            <Badge variant={good ? "success" : "destructive"}>
              {up ? <TrendingUp /> : <TrendingDown />}
              {up ? "+" : ""}
              {trend.pct.toFixed(0)}%
            </Badge>
          )}
        </div>
      )}
      {hint && <div className="text-caption text-muted-foreground">{hint}</div>}
    </>
  );
  if (grouped)
    return (
      <div className={cn("grid content-start gap-3 bg-card px-5 py-4", className)}>{body}</div>
    );
  return <Card className={cn("gap-3 px-5 py-4", className)}>{body}</Card>;
}

/** Percent change from before to now; null when there is no baseline. */
// eslint-disable-next-line react-refresh/only-export-components
export function percentChange(before: number | undefined, now: number): { pct: number } | null {
  if (!before) return null;
  return { pct: ((now - before) / before) * 100 };
}
