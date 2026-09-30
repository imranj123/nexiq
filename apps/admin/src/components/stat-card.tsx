import type { LucideIcon } from "lucide-react";
import { TrendingDown, TrendingUp } from "lucide-react";
import type { ReactNode } from "react";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** A headline number, with an optional trend against an earlier value. */
export function StatCard({
  label,
  value,
  hint,
  icon: Icon,
  trend,
  loading,
  className,
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  icon?: LucideIcon;
  /** Change in percent; positive is shown as good unless invert is set. */
  trend?: { pct: number; invert?: boolean } | null;
  loading?: boolean;
  className?: string;
}) {
  const up = (trend?.pct ?? 0) >= 0;
  const good = trend?.invert ? !up : up;
  return (
    <Card className={cn("gap-3 px-5 py-4", className)}>
      <div className="flex items-center justify-between gap-2 text-sm text-muted-foreground">
        <span>{label}</span>
        {Icon && <Icon className="size-4" aria-hidden="true" />}
      </div>
      {loading ? (
        <Skeleton className="h-8 w-20" />
      ) : (
        <div className="flex flex-wrap items-baseline gap-2">
          <span className="text-3xl font-semibold tracking-tight tabular-nums">{value}</span>
          {trend && Number.isFinite(trend.pct) && (
            <Badge variant={good ? "success" : "destructive"}>
              {up ? <TrendingUp /> : <TrendingDown />}
              {up ? "+" : ""}
              {trend.pct.toFixed(0)}%
            </Badge>
          )}
        </div>
      )}
      {hint && <div className="text-xs text-muted-foreground">{hint}</div>}
    </Card>
  );
}

/** Percent change from before to now; null when there is no baseline. */
// eslint-disable-next-line react-refresh/only-export-components
export function percentChange(before: number | undefined, now: number): { pct: number } | null {
  if (!before) return null;
  return { pct: ((now - before) / before) * 100 };
}
