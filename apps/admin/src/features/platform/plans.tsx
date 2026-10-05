import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { useState } from "react";
import { client, unwrap, type Schemas } from "@/api/client";
import { DataTable } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { formatBytes, formatLimit, formatMoney } from "@/lib/format";
import { isPlatformAdmin } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { pk, usePlans } from "./queries";

type Plan = Schemas["PlanView"];
const GiB = 1024 ** 3;

interface Draft {
  id: string;
  name: string;
  description: string;
  billing: "stripe" | "paymentslk" | "manual";
  self_serve: boolean;
  provider_price_id: string;
  amount: string;
  interval: "month" | "year";
  devices: string;
  seats: string;
  storage: string;
  trial_days: string;
  archived: boolean;
}

const blank: Draft = {
  id: "",
  name: "",
  description: "",
  billing: "manual",
  self_serve: false,
  provider_price_id: "",
  amount: "0",
  interval: "month",
  devices: "",
  seats: "",
  storage: "",
  trial_days: "0",
  archived: false,
};

function toDraft(p: Plan): Draft {
  return {
    id: p.id,
    name: p.name,
    description: p.description,
    billing: p.billing,
    self_serve: p.self_serve,
    provider_price_id: p.provider_price_id ?? "",
    amount: String(p.unit_amount_cents / 100),
    interval: p.interval,
    devices: p.device_limit == null ? "" : String(p.device_limit),
    seats: p.seat_limit == null ? "" : String(p.seat_limit),
    storage: p.storage_bytes == null ? "" : String(Math.round(p.storage_bytes / GiB)),
    trial_days: String(p.trial_days),
    archived: p.archived,
  };
}

const limit = (v: string) => (v === "" ? null : Number(v));
const digits = (v: string) => v.replace(/[^0-9]/g, "");

function PlanDialog({
  editing,
  onClose,
}: {
  editing: { plan?: Plan } | null;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const [d, setD] = useState<Draft>(() => (editing?.plan ? toDraft(editing.plan) : blank));
  const [error, setError] = useState("");
  const isNew = !editing?.plan;
  const save = useMutation({
    mutationFn: () => {
      const common = {
        name: d.name.trim(),
        description: d.description.trim(),
        self_serve: d.billing === "stripe" && d.self_serve,
        unit_amount_cents: Math.round(Number(d.amount || 0) * 100),
        interval: d.interval,
        trial_days: Number(d.trial_days || 0),
      };
      const storage = d.storage === "" ? null : Number(d.storage) * GiB;
      if (isNew) {
        return unwrap(
          client.POST("/v1/platform/plans", {
            body: {
              ...common,
              id: d.id.trim(),
              billing: d.billing,
              provider_price_id:
                d.billing === "stripe" && d.provider_price_id
                  ? d.provider_price_id.trim()
                  : undefined,
              device_limit: limit(d.devices) ?? undefined,
              seat_limit: limit(d.seats) ?? undefined,
              storage_bytes: storage ?? undefined,
            },
          }),
        );
      }
      return unwrap(
        client.PATCH("/v1/platform/plans/{id}", {
          params: { path: { id: d.id } },
          body: {
            ...common,
            provider_price_id:
              d.billing === "stripe" && d.provider_price_id ? d.provider_price_id.trim() : null,
            device_limit: limit(d.devices),
            seat_limit: limit(d.seats),
            storage_bytes: storage,
            archived: d.archived,
          },
        }),
      );
    },
    meta: { success: isNew ? "Plan created" : "Plan saved", silent: true },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.plans });
      onClose();
    },
    onError: (err) => setError(err.message),
  });
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setD({ ...d, [k]: v });
  return (
    <Dialog open={!!editing} onOpenChange={(v) => !v && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            save.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>{isNew ? "New plan" : `Edit ${d.name}`}</DialogTitle>
          </DialogHeader>
          {!isNew && (
            <Alert variant="info">
              <AlertDescription>
                Organizations on this plan keep the limits they were given. Apply the plan to one
                again (its Billing tab) to update it.
              </AlertDescription>
            </Alert>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor="plan-id">Key</Label>
              <Input
                id="plan-id"
                value={d.id}
                onChange={(e) => set("id", e.target.value.toLowerCase())}
                disabled={!isNew}
                placeholder="acme-2027"
                pattern="[a-z0-9][a-z0-9-]{1,38}[a-z0-9]"
                required
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="plan-name">Name</Label>
              <Input
                id="plan-name"
                value={d.name}
                onChange={(e) => set("name", e.target.value)}
                required
              />
            </div>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="plan-description">Description</Label>
            <Input
              id="plan-description"
              value={d.description}
              onChange={(e) => set("description", e.target.value)}
              maxLength={500}
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor="plan-billing">Billing</Label>
              <Select
                value={d.billing}
                onValueChange={(v) => set("billing", v as Draft["billing"])}
                disabled={!isNew}
              >
                <SelectTrigger id="plan-billing" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="stripe">Stripe (self-serve)</SelectItem>
                  <SelectItem value="manual">Manual (sales-led)</SelectItem>
                </SelectContent>
              </Select>
            </div>
            {d.billing === "stripe" && (
              <div className="grid gap-1.5">
                <Label htmlFor="plan-price">Stripe price</Label>
                <Input
                  id="plan-price"
                  value={d.provider_price_id}
                  onChange={(e) => set("provider_price_id", e.target.value.trim())}
                  placeholder="price_1Abc…"
                  className="font-mono"
                />
              </div>
            )}
          </div>
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="grid gap-1.5">
              <Label htmlFor="plan-amount">
                {d.billing === "stripe" ? "Per screen" : "Default monthly"}
              </Label>
              <Input
                id="plan-amount"
                inputMode="decimal"
                value={d.amount}
                onChange={(e) => set("amount", e.target.value.replace(/[^0-9.]/g, ""))}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="plan-interval">Every</Label>
              <Select
                value={d.interval}
                onValueChange={(v) => set("interval", v as Draft["interval"])}
              >
                <SelectTrigger id="plan-interval" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="month">Month</SelectItem>
                  <SelectItem value="year">Year</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="plan-trial">Trial days</Label>
              <Input
                id="plan-trial"
                inputMode="numeric"
                value={d.trial_days}
                onChange={(e) => set("trial_days", digits(e.target.value))}
              />
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-3">
            {(
              [
                ["devices", "Screens"],
                ["seats", "Seats"],
                ["storage", "Storage (GiB)"],
              ] as const
            ).map(([k, label]) => (
              <div key={k} className="grid gap-1.5">
                <Label htmlFor={`plan-${k}`}>{label}</Label>
                <Input
                  id={`plan-${k}`}
                  inputMode="numeric"
                  placeholder="Unlimited"
                  value={d[k]}
                  onChange={(e) => set(k, digits(e.target.value))}
                />
              </div>
            ))}
          </div>
          {d.billing === "stripe" && (
            <div className="flex items-center justify-between gap-4 rounded-xl border p-3">
              <Label htmlFor="plan-self-serve" className="font-normal">
                Offer it at signup and on the billing page
              </Label>
              <Switch
                id="plan-self-serve"
                checked={d.self_serve}
                onCheckedChange={(v) => set("self_serve", v)}
              />
            </div>
          )}
          {!isNew && (
            <div className="flex items-center justify-between gap-4 rounded-xl border p-3">
              <Label htmlFor="plan-archived" className="font-normal">
                Archived: no one new can join it
              </Label>
              <Switch
                id="plan-archived"
                checked={d.archived}
                onCheckedChange={(v) => set("archived", v)}
              />
            </div>
          )}
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {isNew ? "Create" : "Save"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function PlansPage() {
  const admin = isPlatformAdmin(useMe().data);
  const plans = usePlans();
  const [editing, setEditing] = useState<{ plan?: Plan } | null>(null);
  const columns: ColumnDef<Plan, unknown>[] = [
    {
      accessorKey: "name",
      header: "Plan",
      cell: ({ row }) => (
        <div className="grid">
          <span className="flex items-center gap-2 font-medium">
            {row.original.name}
            {row.original.archived && <Badge variant="secondary">Archived</Badge>}
            {row.original.self_serve && <Badge variant="info">Self-serve</Badge>}
          </span>
          <span className="font-mono text-xs text-muted-foreground">{row.original.id}</span>
        </div>
      ),
    },
    {
      accessorKey: "billing",
      header: "Billing",
      cell: ({ row }) =>
        row.original.billing === "stripe" ? (
          row.original.provider_price_id ? (
            "Stripe"
          ) : (
            <span className="text-warning">Stripe · no price yet</span>
          )
        ) : (
          "Manual"
        ),
    },
    {
      id: "price",
      header: "Price",
      cell: ({ row }) =>
        `${formatMoney(row.original.unit_amount_cents, row.original.currency)} / ${row.original.interval}`,
    },
    {
      id: "limits",
      header: "Limits",
      cell: ({ row }) =>
        `${formatLimit(row.original.device_limit)} screens · ${formatLimit(row.original.seat_limit)} seats · ${formatLimit(row.original.storage_bytes, (n) => formatBytes(n))}`,
    },
    { accessorKey: "organizations", header: "Organizations" },
  ];
  return (
    <div className="grid gap-6">
      <PageHeader
        title="Plans"
        description="What organizations can be on. Stripe plans are sold at signup; manual plans are sales-led contracts."
        actions={
          admin && (
            <Button className="rounded-full" onClick={() => setEditing({})}>
              <Plus /> New plan
            </Button>
          )
        }
      />
      <DataTable
        columns={columns}
        data={plans.data}
        loading={plans.isPending}
        onRowClick={admin ? (plan) => setEditing({ plan }) : undefined}
      />
      {editing && (
        <PlanDialog
          key={editing.plan?.id ?? "new"}
          editing={editing}
          onClose={() => setEditing(null)}
        />
      )}
    </div>
  );
}
