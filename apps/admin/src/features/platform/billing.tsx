import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { client, unwrap, type Schemas } from "@/api/client";
import { StatCard, StatGroup } from "@/components/stat-card";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { formatBytes, formatDate, formatLimit, formatMoney } from "@/lib/format";
import { isPlatformAdmin } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { pk, useOrgBilling, usePlanOptions } from "./queries";

type Update = Schemas["OrgBillingUpdate"];

/** A limit field: blank is unlimited. */
function LimitInput({
  id,
  label,
  value,
  onChange,
  disabled,
  hint,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  disabled: boolean;
  hint?: string;
}) {
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        inputMode="numeric"
        placeholder="Unlimited"
        value={value}
        onChange={(e) => onChange(e.target.value.replace(/[^0-9]/g, ""))}
        disabled={disabled}
      />
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

const toLimit = (v: string) => (v === "" ? null : Number(v));
const fromLimit = (n: number | null | undefined) => (n == null ? "" : String(n));
const GiB = 1024 ** 3;

/** The Billing tab of an organization in the platform console. */
export function OrgBilling({ orgId }: { orgId: string }) {
  const admin = isPlatformAdmin(useMe().data);
  const billing = useOrgBilling(orgId);
  const qc = useQueryClient();
  const planOptions = usePlanOptions(billing.data?.plan);
  const [edits, setEdits] = useState<
    Partial<Record<"devices" | "seats" | "storage" | "mrr" | "note", string>>
  >({});
  const save = useMutation({
    mutationFn: (body: Update) =>
      unwrap(
        client.PATCH("/v1/platform/orgs/{id}/billing", { params: { path: { id: orgId } }, body }),
      ),
    meta: { success: "Saved" },
    onSuccess: (data) => {
      qc.setQueryData(pk.orgBilling(orgId), data);
      void qc.invalidateQueries({ queryKey: pk.org(orgId) });
      setEdits({});
    },
  });

  const b = billing.data;
  if (billing.isPending || !b) return <Skeleton className="h-64" />;
  const manual = b.plan_detail.billing === "manual";
  const e = b.entitlements;
  const field = (k: keyof typeof edits, current: string) => edits[k] ?? current;
  const storageGiB = e.storage_bytes == null ? "" : String(Math.round(e.storage_bytes / GiB));

  return (
    <div className="grid gap-6">
      <StatGroup className="sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          label="Screens"
          value={`${b.usage.devices} / ${formatLimit(e.device_limit)}`}
          hint={e.device_limit !== e.plan_device_limit ? "Capped by the trial" : undefined}
        />
        <StatCard label="Seats" value={`${b.usage.seats} / ${formatLimit(e.seat_limit)}`} />
        <StatCard
          label="Storage"
          value={formatBytes(b.usage.storage_bytes)}
          hint={`of ${formatLimit(e.storage_bytes, (n) => formatBytes(n))}`}
        />
        <StatCard label="MRR" value={formatMoney(b.mrr_cents, b.plan_detail.currency)} />
      </StatGroup>
      {b.dunning !== "good" && (
        <Alert variant={b.dunning === "overdue" ? "warning" : "destructive"}>
          <AlertDescription>
            Overdue since {formatDate(b.past_due_since)}: editing{" "}
            {b.dunning === "overdue" ? `pauses ${formatDate(b.locks_at)}` : "is paused"}, changes{" "}
            {b.dunning === "frozen" ? "are paused" : `pause ${formatDate(b.freezes_at)}`}. Screens
            keep playing.
          </AlertDescription>
        </Alert>
      )}
      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              Plan <StatusBadge status={b.status} />
            </CardTitle>
            <CardDescription>
              {manual
                ? "Sales-led: NEXIQ sets its status and revenue here."
                : b.subscription.id
                  ? `Stripe subscription ${b.subscription.id}, ${b.subscription.quantity ?? "?"} screens billed, renews ${formatDate(b.subscription.current_period_end)}.`
                  : "Self-serve: the owner subscribes from the organization's Billing page."}
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 text-sm">
            <div className="grid gap-1.5">
              <Label htmlFor="billing-plan">Plan</Label>
              <Select
                value={b.plan}
                onValueChange={(plan) => save.mutate({ plan })}
                disabled={!admin || save.isPending}
              >
                <SelectTrigger id="billing-plan" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {planOptions.map((p) => (
                    <SelectItem key={p.value} value={p.value}>
                      {p.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">
                Choosing a plan gives the organization that plan's limits, replacing overrides.
              </p>
            </div>
            {manual && (
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-1.5">
                  <Label htmlFor="billing-status">Status</Label>
                  <Select
                    value={b.status === "trialing" ? "active" : b.status}
                    onValueChange={(status) => save.mutate({ status: status as Update["status"] })}
                    disabled={!admin || save.isPending}
                  >
                    <SelectTrigger id="billing-status" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="active">Paid up</SelectItem>
                      <SelectItem value="past_due">Past due (starts dunning)</SelectItem>
                      <SelectItem value="canceled">Canceled</SelectItem>
                      <SelectItem value="none">Not billed</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="billing-mrr">
                    Monthly amount ({b.plan_detail.currency.toUpperCase()})
                  </Label>
                  <Input
                    id="billing-mrr"
                    inputMode="decimal"
                    value={field("mrr", String(b.mrr_cents / 100))}
                    onChange={(ev) =>
                      setEdits({ ...edits, mrr: ev.target.value.replace(/[^0-9.]/g, "") })
                    }
                    onBlur={() => {
                      if (edits.mrr === undefined) return;
                      const cents = Math.round(Number(edits.mrr || 0) * 100);
                      if (cents !== b.mrr_cents) save.mutate({ mrr_cents: cents });
                      else setEdits({ ...edits, mrr: undefined });
                    }}
                    disabled={!admin}
                  />
                </div>
              </div>
            )}
            {b.dunning !== "good" && admin && (
              <Button
                variant="outline"
                className="justify-self-start"
                onClick={() => save.mutate({ past_due_since: null })}
                disabled={save.isPending}
              >
                End dunning
              </Button>
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Limits</CardTitle>
            <CardDescription>
              Overrides for this organization. Blank is unlimited. Plan:{" "}
              {formatLimit(b.plan_detail.device_limit)} screens,{" "}
              {formatLimit(b.plan_detail.seat_limit)} seats,{" "}
              {formatLimit(b.plan_detail.storage_bytes, (n) => formatBytes(n))}.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form
              className="grid gap-4"
              onSubmit={(ev) => {
                ev.preventDefault();
                const body: Update = {};
                if (edits.devices !== undefined) body.device_limit = toLimit(edits.devices);
                if (edits.seats !== undefined) body.seat_limit = toLimit(edits.seats);
                if (edits.storage !== undefined)
                  body.storage_bytes = edits.storage === "" ? null : Number(edits.storage) * GiB;
                if (edits.note !== undefined) body.note = edits.note;
                save.mutate(body);
              }}
            >
              <div className="grid gap-4 sm:grid-cols-3">
                <LimitInput
                  id="limit-devices"
                  label="Screens"
                  value={field("devices", fromLimit(e.plan_device_limit))}
                  onChange={(v) => setEdits({ ...edits, devices: v })}
                  disabled={!admin}
                />
                <LimitInput
                  id="limit-seats"
                  label="Seats"
                  value={field("seats", fromLimit(e.seat_limit))}
                  onChange={(v) => setEdits({ ...edits, seats: v })}
                  disabled={!admin}
                />
                <LimitInput
                  id="limit-storage"
                  label="Storage (GiB)"
                  value={field("storage", storageGiB)}
                  onChange={(v) => setEdits({ ...edits, storage: v })}
                  disabled={!admin}
                />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="billing-note">Note</Label>
                <Textarea
                  id="billing-note"
                  value={field("note", b.note ?? "")}
                  onChange={(ev) => setEdits({ ...edits, note: ev.target.value })}
                  placeholder="Contract, PO number, invoicing contact…"
                  disabled={!admin}
                  maxLength={2000}
                />
              </div>
              {admin && (
                <Button
                  type="submit"
                  className="justify-self-start"
                  disabled={save.isPending || Object.keys(edits).length === 0}
                >
                  Save
                </Button>
              )}
            </form>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
