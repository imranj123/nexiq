import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  Building2,
  CircleCheck,
  CircleDollarSign,
  CircleX,
  CreditCard,
  Monitor,
  Users,
  Wifi,
} from "lucide-react";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { Area, AreaChart, Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { PageHeader } from "@/components/page-header";
import { StatCard, StatGroup } from "@/components/stat-card";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatMoney, formatNumber, formatRelative, formatShare } from "@/lib/format";
import { fetchAuditPage, pk, usePlatformSeries, usePlatformStats } from "./queries";

const activationsConfig = {
  activations: { label: "Screens activated", color: "var(--chart-1)" },
  orgs: { label: "New organizations", color: "var(--chart-2)" },
} satisfies ChartConfig;

const fleetConfig = {
  claimed: { label: "Claimed", color: "var(--chart-3)" },
  online: { label: "Online", color: "var(--success)" },
} satisfies ChartConfig;

const shortDay = (iso: string) =>
  new Date(iso + (iso.length === 10 ? "T00:00:00Z" : "")).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });

function Health() {
  // The stats poll doubles as the health check: it fails when the console
  // can't reach the platform.
  const stats = usePlatformStats();
  if (stats.isPending) return <Skeleton className="h-5 w-32" />;
  return (
    <div className="flex items-center gap-2 text-sm" role="status">
      {stats.isError ? (
        <>
          <CircleX className="size-4 text-destructive" /> Platform unreachable
        </>
      ) : (
        <>
          <CircleCheck className="size-4 text-success" /> Healthy · updated{" "}
          {formatRelative(new Date(stats.dataUpdatedAt).toISOString())}
        </>
      )}
    </div>
  );
}

function RecentActivity() {
  const recent = useQuery({
    queryKey: [...pk.audit({}), "recent"],
    queryFn: () => fetchAuditPage({}),
  });
  const items = recent.data?.items.slice(0, 8) ?? [];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Recent activity</CardTitle>
        <CardDescription>The latest entries in the audit trail.</CardDescription>
        <CardAction>
          <Link to="/audit" className="text-sm text-primary hover:underline">
            All activity
          </Link>
        </CardAction>
      </CardHeader>
      <CardContent>
        {recent.isPending ? (
          <Skeleton className="h-48" />
        ) : items.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nothing recorded yet.</p>
        ) : (
          <ol className="space-y-3">
            {items.map((e) => (
              <li key={e.id} className="flex items-start gap-3 text-sm">
                <Activity
                  className="mt-0.5 size-4 shrink-0 text-muted-foreground"
                  aria-hidden="true"
                />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant="secondary" className="font-mono">
                      {e.action}
                    </Badge>
                    <span className="truncate text-muted-foreground">
                      {e.actor_email || e.actor_type}
                    </span>
                  </div>
                </div>
                <span className="shrink-0 text-xs text-muted-foreground">
                  {formatRelative(e.at)}
                </span>
              </li>
            ))}
          </ol>
        )}
      </CardContent>
    </Card>
  );
}

export function PlatformDashboard() {
  const [days, setDays] = useState(30);
  const stats = usePlatformStats();
  const series = usePlatformSeries(days);
  const s = stats.data;

  const growth = useMemo(() => {
    const orgs = new Map(series.data?.new_organizations.map((d) => [d.day, d.count]));
    return (
      series.data?.activations.map((d) => ({
        day: d.day,
        activations: d.count,
        orgs: orgs.get(d.day) ?? 0,
      })) ?? []
    );
  }, [series.data]);
  const fleet = useMemo(
    () => series.data?.fleet.map((p) => ({ at: p.at, claimed: p.claimed, online: p.online })) ?? [],
    [series.data],
  );

  return (
    <>
      <PageHeader
        title="Overview"
        description="The whole platform at a glance."
        actions={<Health />}
      />

      <StatGroup className="sm:grid-cols-2 xl:grid-cols-3">
        <StatCard
          label="Organizations"
          icon={Building2}
          loading={stats.isPending}
          value={formatNumber(s?.organizations)}
          hint={
            s &&
            `${formatNumber(s.active_organizations)} active · ${formatNumber(s.new_organizations_30d)} new in 30 days`
          }
        />
        <StatCard
          label="Screens in service"
          icon={Monitor}
          loading={stats.isPending}
          value={formatNumber(s?.claimed_devices)}
          hint={
            s &&
            `${formatNumber(s.devices - s.claimed_devices)} in stock of ${formatNumber(s.devices)}`
          }
        />
        <StatCard
          label="Online now"
          icon={Wifi}
          loading={stats.isPending}
          value={s ? formatShare(s.online_devices, s.claimed_devices) : "—"}
          hint={
            s && `${formatNumber(s.online_devices)} of ${formatNumber(s.claimed_devices)} screens`
          }
        />
        <StatCard
          label="Accounts"
          icon={Users}
          loading={stats.isPending}
          value={formatNumber(s?.accounts)}
          hint="Members of any organization"
        />
        <StatCard
          label="MRR"
          icon={CircleDollarSign}
          loading={stats.isPending}
          value={formatMoney(s?.billing.mrr_cents, s?.billing.currency)}
          hint={s && `${formatMoney(s.billing.arr_cents, s.billing.currency)} a year`}
        />
        <StatCard
          label="Paying"
          icon={CreditCard}
          loading={stats.isPending}
          value={formatNumber(s?.billing.paying)}
          hint={
            s &&
            `${formatNumber(s.billing.trialing)} trialing · ${formatNumber(s.billing.past_due)} past due`
          }
        />
      </StatGroup>

      <div className="flex justify-end">
        <ToggleGroup
          type="single"
          value={String(days)}
          onValueChange={(v) => v && setDays(Number(v))}
          aria-label="Period"
        >
          <ToggleGroupItem value="7">7 days</ToggleGroupItem>
          <ToggleGroupItem value="30">30 days</ToggleGroupItem>
          <ToggleGroupItem value="90">90 days</ToggleGroupItem>
        </ToggleGroup>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Growth</CardTitle>
            <CardDescription>Screens activated and organizations created per day.</CardDescription>
          </CardHeader>
          <CardContent>
            {series.isPending ? (
              <Skeleton className="aspect-video" />
            ) : (
              <ChartContainer config={activationsConfig} className="aspect-[16/8] w-full">
                <BarChart data={growth} margin={{ left: -20, right: 8 }}>
                  <CartesianGrid vertical={false} />
                  <XAxis
                    dataKey="day"
                    tickLine={false}
                    axisLine={false}
                    tickMargin={8}
                    minTickGap={24}
                    tickFormatter={shortDay}
                  />
                  <YAxis tickLine={false} axisLine={false} allowDecimals={false} width={48} />
                  <ChartTooltip
                    cursor={false}
                    content={<ChartTooltipContent labelFormatter={(l) => shortDay(String(l))} />}
                  />
                  <Bar
                    dataKey="activations"
                    fill="var(--color-activations)"
                    radius={[4, 4, 0, 0]}
                  />
                  <Bar dataKey="orgs" fill="var(--color-orgs)" radius={[4, 4, 0, 0]} />
                </BarChart>
              </ChartContainer>
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Fleet online</CardTitle>
            <CardDescription>Claimed and connected screens, hourly.</CardDescription>
          </CardHeader>
          <CardContent>
            {series.isPending ? (
              <Skeleton className="aspect-video" />
            ) : fleet.length < 2 ? (
              <div className="flex aspect-[16/8] items-center justify-center rounded-xl border border-dashed text-sm text-muted-foreground">
                History builds up hourly from now on.
              </div>
            ) : (
              <ChartContainer config={fleetConfig} className="aspect-[16/8] w-full">
                <AreaChart data={fleet} margin={{ left: -20, right: 8 }}>
                  <CartesianGrid vertical={false} />
                  <XAxis
                    dataKey="at"
                    tickLine={false}
                    axisLine={false}
                    tickMargin={8}
                    minTickGap={32}
                    tickFormatter={shortDay}
                  />
                  <YAxis tickLine={false} axisLine={false} allowDecimals={false} width={48} />
                  <ChartTooltip
                    content={
                      <ChartTooltipContent
                        labelFormatter={(l) => new Date(String(l)).toLocaleString()}
                      />
                    }
                  />
                  <Area
                    dataKey="claimed"
                    type="monotone"
                    fill="var(--color-claimed)"
                    fillOpacity={0.15}
                    stroke="var(--color-claimed)"
                  />
                  <Area
                    dataKey="online"
                    type="monotone"
                    fill="var(--color-online)"
                    fillOpacity={0.25}
                    stroke="var(--color-online)"
                  />
                </AreaChart>
              </ChartContainer>
            )}
          </CardContent>
        </Card>
      </div>

      <RecentActivity />
    </>
  );
}
