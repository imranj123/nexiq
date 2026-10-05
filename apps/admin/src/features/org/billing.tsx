import {
  CreditCard,
  ExternalLink,
  FileText,
  Loader2,
  Monitor,
  PartyPopper,
  Users,
  HardDrive,
} from "lucide-react";
import { useState, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import { client, unwrap, type Schemas } from "@/api/client";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { Skeleton } from "@/components/ui/skeleton";
import { formatBytes, formatDate, formatLimit, formatMoney } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useBilling, useInvoices, type Billing } from "./queries";

type Plan = Schemas["PlanView"];

/** What a plan costs, as a line under its name. */
function planPrice(p: Plan): string {
  if (p.billing === "manual") return "Contracted";
  const amount = formatMoney(p.unit_amount_cents, p.currency);
  return p.pricing === "flat"
    ? `${amount} a ${p.interval}`
    : `${amount} per screen a ${p.interval}`;
}

/** A plan's price unit, after the amount on its card. */
function priceUnit(p: Plan): string {
  return p.pricing === "flat" ? `/ ${p.interval}` : `per screen / ${p.interval}`;
}

function Meter({
  icon: Icon,
  label,
  used,
  limit,
  format = (n) => n.toLocaleString(),
}: {
  icon: typeof Monitor;
  label: string;
  used: number;
  limit: number | null | undefined;
  format?: (n: number) => string;
}) {
  const pct = limit ? Math.min(100, Math.round((used / limit) * 100)) : 0;
  const full = limit != null && used >= limit;
  return (
    <div className="grid gap-2">
      <div className="flex items-center justify-between gap-2 text-sm">
        <span className="flex items-center gap-2 font-medium">
          <Icon className="size-4 text-muted-foreground" aria-hidden="true" /> {label}
        </span>
        <span className={full ? "font-medium text-warning" : "text-muted-foreground"}>
          {format(used)} of {formatLimit(limit, format)}
        </span>
      </div>
      {limit != null && <Progress value={pct} aria-label={`${label} used`} />}
    </div>
  );
}

/** Where the organization stands with payment, in words. */
function Standing({ b }: { b: Billing }): ReactNode {
  switch (b.dunning) {
    case "overdue":
      return (
        <Alert variant="warning">
          <AlertTitle>Payment is overdue</AlertTitle>
          <AlertDescription>
            Everything works for now. Editing pauses on {formatDate(b.locks_at)} unless the bill is
            settled. Screens keep playing either way.
          </AlertDescription>
        </Alert>
      );
    case "locked":
      return (
        <Alert variant="destructive">
          <AlertTitle>Editing is paused</AlertTitle>
          <AlertDescription>
            Payment is more than 14 days late. Screens keep playing what they have; on{" "}
            {formatDate(b.freezes_at)} other changes pause too.
          </AlertDescription>
        </Alert>
      );
    case "frozen":
      return (
        <Alert variant="destructive">
          <AlertTitle>Changes are paused</AlertTitle>
          <AlertDescription>
            Payment is more than 30 days late. Screens keep playing what they have. Settle the bill
            to carry on.
          </AlertDescription>
        </Alert>
      );
  }
  if (b.status === "pending") {
    const days = b.plan_detail.trial_days;
    return (
      <Alert variant="info">
        <CreditCard />
        <AlertTitle>Add a card to start{days > 0 ? ` your ${days}-day free trial` : ""}</AlertTitle>
        <AlertDescription>
          Screens can be added once a card is on file. You won't be charged
          {days > 0 ? " until the trial ends" : " until you subscribe"}, and you can cancel before
          then.
        </AlertDescription>
      </Alert>
    );
  }
  if (b.status === "trialing" && b.subscription.id && b.trial_ends_at) {
    return (
      <Alert variant="info">
        <AlertTitle>Trial until {formatDate(b.trial_ends_at)}</AlertTitle>
        <AlertDescription>
          The trial runs up to {b.entitlements.device_limit} screens. Your card is charged when it
          ends, and the plan's full allowance starts then.
        </AlertDescription>
      </Alert>
    );
  }
  if (b.status === "trialing" && !b.subscription.id && b.trial_ends_at) {
    return (
      <Alert variant="info">
        <AlertTitle>Trial until {formatDate(b.trial_ends_at)}</AlertTitle>
        <AlertDescription>
          A trial runs up to {b.entitlements.device_limit} screens. Subscribe to keep going after it
          ends and to add more; the rest of the trial carries over.
        </AlertDescription>
      </Alert>
    );
  }
  return null;
}

function statusLabel(b: Billing): string {
  if (b.status === "pending") return "Card needed";
  if (b.status === "trialing" && b.trial_ends_at)
    return `Trial until ${formatDate(b.trial_ends_at)}`;
  if (b.subscription.cancel_at_period_end && b.subscription.current_period_end)
    return `Ends ${formatDate(b.subscription.current_period_end)}`;
  return "";
}

export function BillingPage() {
  const { data: me } = useMe();
  const owner = can(me, "owner");
  const [params] = useSearchParams();
  const returning = params.get("checkout") === "done";
  // Coming back from Checkout, the webhook may still be on its way.
  const billing = useBilling(returning ? 3000 : undefined);
  const [busy, setBusy] = useState<string>();
  const [error, setError] = useState("");

  async function go(key: string, open: () => Promise<{ url: string }>) {
    setBusy(key);
    setError("");
    try {
      const { url } = await open();
      window.location.assign(url);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't open billing");
      setBusy(undefined);
    }
  }
  const checkout = (plan: string) =>
    go(plan, () => unwrap(client.POST("/v1/billing/checkout", { body: { plan } })));
  const portal = () => go("portal", () => unwrap(client.POST("/v1/billing/portal")));

  const b = billing.data;
  const subscribed = !!b?.subscription.id && b.status !== "canceled" && b.status !== "pending";
  const invoices = useInvoices(!!b?.can_manage);
  return (
    <div className="grid gap-6">
      <PageHeader
        title="Billing"
        description="Your plan, what it allows and what you use."
        actions={
          owner &&
          b?.can_manage && (
            <Button variant="outline" onClick={portal} disabled={!!busy}>
              {busy === "portal" ? <Loader2 className="animate-spin" /> : <ExternalLink />}
              Manage payment
            </Button>
          )
        }
      />
      {returning && !subscribed && (
        <Alert variant="info">
          <PartyPopper />
          <AlertTitle>
            {b?.status === "pending"
              ? "Thanks! Starting your trial…"
              : "Thanks! Setting up your subscription…"}
          </AlertTitle>
          <AlertDescription>It shows here in a moment.</AlertDescription>
        </Alert>
      )}
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {billing.isPending || !b ? (
        <Skeleton className="h-64" />
      ) : (
        <>
          <Standing b={b} />
          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle className="flex flex-wrap items-center gap-2">
                  {b.plan_detail.name}{" "}
                  <StatusBadge status={b.status} label={statusLabel(b) || undefined} />
                </CardTitle>
                <CardDescription>{planPrice(b.plan_detail)}</CardDescription>
              </CardHeader>
              <CardContent className="grid gap-3 text-sm">
                {subscribed ? (
                  <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
                    {b.plan_detail.pricing === "per_screen" && (
                      <>
                        <dt className="text-muted-foreground">Screens billed</dt>
                        <dd>{b.subscription.quantity ?? "—"}</dd>
                      </>
                    )}
                    <dt className="text-muted-foreground">
                      {b.subscription.cancel_at_period_end ? "Ends" : "Renews"}
                    </dt>
                    <dd>{formatDate(b.subscription.current_period_end)}</dd>
                  </dl>
                ) : b.plan_detail.billing === "manual" ? (
                  <p className="text-muted-foreground">
                    Invoiced by NEXIQ under your agreement. Contact your account manager for
                    changes.
                  </p>
                ) : (
                  <p className="text-muted-foreground">
                    No subscription yet.{" "}
                    {owner ? "Choose a plan below." : "An owner subscribes from this page."}
                  </p>
                )}
                {subscribed && owner && (
                  <p className="text-muted-foreground">
                    Change the plan, the card or cancel in{" "}
                    <button type="button" className="text-primary hover:underline" onClick={portal}>
                      the billing portal
                    </button>
                    .
                    {b.plan_detail.pricing === "per_screen" &&
                      " Adding or removing screens updates the bill by itself."}
                  </p>
                )}
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitle>Usage</CardTitle>
                <CardDescription>
                  What the organization uses of what its plan allows.
                </CardDescription>
              </CardHeader>
              <CardContent className="grid gap-5">
                <Meter
                  icon={Monitor}
                  label="Screens"
                  used={b.usage.devices}
                  limit={b.entitlements.device_limit}
                />
                <Meter
                  icon={Users}
                  label="Seats"
                  used={b.usage.seats}
                  limit={b.entitlements.seat_limit}
                />
                <Meter
                  icon={HardDrive}
                  label="Media storage"
                  used={b.usage.storage_bytes}
                  limit={b.entitlements.storage_bytes}
                  format={(n) => formatBytes(n)}
                />
              </CardContent>
            </Card>
          </div>
          {!subscribed && b.plans.length > 0 && (
            <section className="grid gap-4" aria-labelledby="plans-heading">
              <h2 id="plans-heading" className="text-lg font-semibold">
                Plans
              </h2>
              {!b.available && (
                <Alert variant="info">
                  <CreditCard />
                  <AlertDescription>
                    Online payment isn't set up on this installation. Contact sales to subscribe.
                  </AlertDescription>
                </Alert>
              )}
              <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                {b.plans.map((p) => (
                  <Card key={p.id}>
                    <CardHeader>
                      <CardTitle className="flex items-center gap-2">
                        {p.name}
                        {p.id === b.plan && <Badge variant="secondary">Current</Badge>}
                      </CardTitle>
                      <CardDescription>{p.description}</CardDescription>
                    </CardHeader>
                    <CardContent className="grid gap-4 text-sm">
                      <div className="text-2xl font-semibold tracking-tight">
                        {formatMoney(p.unit_amount_cents, p.currency)}
                        <span className="text-sm font-normal text-muted-foreground">
                          {" "}
                          {priceUnit(p)}
                        </span>
                      </div>
                      <ul className="grid gap-1 text-muted-foreground">
                        <li>Up to {formatLimit(p.device_limit)} screens</li>
                        {p.trial_days > 0 && <li>{p.trial_days}-day free trial</li>}
                        <li>{formatLimit(p.seat_limit)} seats</li>
                        <li>{formatLimit(p.storage_bytes, (n) => formatBytes(n))} of media</li>
                      </ul>
                      {owner && (
                        <Button
                          className="rounded-full"
                          onClick={() => void checkout(p.id)}
                          disabled={!b.available || !!busy}
                        >
                          {busy === p.id && <Loader2 className="animate-spin" />}
                          {b.status === "pending" && p.trial_days > 0
                            ? "Start free trial"
                            : "Subscribe"}
                        </Button>
                      )}
                    </CardContent>
                  </Card>
                ))}
              </div>
            </section>
          )}
          {b.can_manage && (
            <Card>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <FileText className="size-4 text-muted-foreground" aria-hidden="true" /> Invoices
                </CardTitle>
                <CardDescription>From {providerName(b.provider)}, newest first.</CardDescription>
              </CardHeader>
              <CardContent>
                {invoices.isPending ? (
                  <Skeleton className="h-20" />
                ) : invoices.isError ? (
                  <p className="text-sm text-muted-foreground">
                    Invoices can't be read right now. Try again shortly.
                  </p>
                ) : !invoices.data?.items.length ? (
                  <p className="text-sm text-muted-foreground">No invoices yet.</p>
                ) : (
                  <ul className="divide-y text-sm">
                    {invoices.data.items.map((inv) => (
                      <li key={inv.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2">
                        <span className="font-medium">{inv.number || inv.id}</span>
                        <span className="text-muted-foreground">{formatDate(inv.created_at)}</span>
                        <span>{formatMoney(inv.total_cents, inv.currency)}</span>
                        <StatusBadge status={inv.status} />
                        {inv.url && (
                          <a
                            className="ml-auto inline-flex items-center gap-1 text-primary hover:underline"
                            href={inv.url}
                            target="_blank"
                            rel="noreferrer"
                          >
                            View <ExternalLink className="size-3" aria-hidden="true" />
                          </a>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </CardContent>
            </Card>
          )}
        </>
      )}
    </div>
  );
}

function providerName(p: Billing["provider"]): string {
  return p === "paymentslk" ? "payments.lk" : p === "stripe" ? "Stripe" : "the payment provider";
}
