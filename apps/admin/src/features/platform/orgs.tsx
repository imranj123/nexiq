import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { Building2, Check, Loader2, Plus, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { client, unwrap, type Schemas } from "@/api/client";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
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
import { toast } from "@/components/ui/toast";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatDate } from "@/lib/format";
import { hostConfig } from "@/lib/host";
import { isPlatformAdmin } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useQueryFlag } from "@/lib/use-query-flag";
import { pk, useOrgs, usePlanOptions } from "./queries";

type PlatformOrg = Schemas["PlatformOrg"];

/** A slug suggestion from a name: lower case, hyphens, 40 characters. */
function slugify(name: string): string {
  return name
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 40)
    .replace(/-+$/, "");
}

function useDebounced<T>(value: T, ms = 300): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

/** Live availability of a slug, as the server judges it. */
export function useSlugCheck(slug: string) {
  const debounced = useDebounced(slug);
  return useQuery({
    queryKey: ["platform", "slug", debounced],
    queryFn: () =>
      unwrap(client.GET("/v1/platform/slugs/{slug}", { params: { path: { slug: debounced } } })),
    enabled: debounced.length >= 3,
    staleTime: 5_000,
  });
}

export function SlugField({
  id,
  value,
  onChange,
}: {
  id: string;
  value: string;
  onChange: (v: string) => void;
}) {
  const check = useSlugCheck(value);
  const domain =
    hostConfig()
      .app_url.replace(/^https?:\/\/app\./, "")
      .replace(/\/$/, "") || "<domain>";
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>Address</Label>
      <div className="flex items-center rounded-lg border border-input focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50 dark:bg-input/20">
        <Input
          id={id}
          value={value}
          onChange={(e) => onChange(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, ""))}
          className="border-0 shadow-none focus-visible:ring-0 dark:bg-transparent"
          aria-describedby={`${id}-status`}
          minLength={3}
          maxLength={40}
          required
        />
        <span className="pr-3 text-sm whitespace-nowrap text-muted-foreground">.{domain}</span>
      </div>
      <p id={`${id}-status`} className="flex items-center gap-1.5 text-xs" aria-live="polite">
        {value.length < 3 ? (
          <span className="text-muted-foreground">3–40 letters, digits and hyphens.</span>
        ) : check.isFetching ? (
          <span className="flex items-center gap-1.5 text-muted-foreground">
            <Loader2 className="size-3 animate-spin" /> Checking…
          </span>
        ) : check.data?.available ? (
          <span className="flex items-center gap-1.5 text-success">
            <Check className="size-3" /> Available
          </span>
        ) : check.data ? (
          <span className="flex items-center gap-1.5 text-destructive">
            <X className="size-3" /> {check.data.reason || "Taken"}
          </span>
        ) : null}
      </p>
    </div>
  );
}

function CreateOrgDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [step, setStep] = useState(0);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [plan, setPlan] = useState("standard");
  const planOptions = usePlanOptions();
  const [owner, setOwner] = useState("");
  const [error, setError] = useState("");
  const check = useSlugCheck(slug);

  const reset = () => {
    setStep(0);
    setName("");
    setSlug("");
    setSlugEdited(false);
    setPlan("standard");
    setOwner("");
    setError("");
  };

  const create = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/platform/orgs", {
          body: { name: name.trim(), slug, plan, owner_email: owner.trim() },
        }),
      ),
    meta: { silent: true },
    onSuccess: ({ org, invite }) => {
      toast.success(`${org.name} created`, `${invite.email} is invited as its owner.`);
      void qc.invalidateQueries({ queryKey: pk.orgsAll });
      void qc.invalidateQueries({ queryKey: pk.stats });
      onOpenChange(false);
      reset();
      navigate(`/orgs/${org.id}`);
    },
    onError: (err) => setError(err.message),
  });

  const steps = ["Name", "Plan", "Owner"];
  const canNext =
    step === 0
      ? name.trim().length > 0 && slug.length >= 3 && check.data?.available === true
      : true;

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) reset();
        onOpenChange(o);
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <form
          className="grid gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            if (step < 2) setStep(step + 1);
            else create.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>New organization</DialogTitle>
            <DialogDescription>
              Its owner gets an invitation by email to set up their account.
            </DialogDescription>
          </DialogHeader>
          <ol className="flex items-center gap-2 text-xs" aria-label="Steps">
            {steps.map((label, i) => (
              <li
                key={label}
                className="flex items-center gap-2"
                aria-current={i === step ? "step" : undefined}
              >
                <span
                  className={`flex size-6 items-center justify-center rounded-full font-semibold ${i <= step ? "bg-primary text-primary-foreground" : "bg-muted text-muted-foreground"}`}
                >
                  {i < step ? <Check className="size-3.5" /> : i + 1}
                </span>
                <span className={i === step ? "font-medium" : "text-muted-foreground"}>
                  {label}
                </span>
                {i < steps.length - 1 && <span className="h-px w-6 bg-border" aria-hidden="true" />}
              </li>
            ))}
          </ol>

          {step === 0 && (
            <div className="grid gap-4">
              <div className="grid gap-2">
                <Label htmlFor="org-name">Name</Label>
                <Input
                  id="org-name"
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (!slugEdited) setSlug(slugify(e.target.value));
                  }}
                  maxLength={120}
                  required
                />
              </div>
              <SlugField
                id="org-slug"
                value={slug}
                onChange={(v) => {
                  setSlugEdited(true);
                  setSlug(v);
                }}
              />
            </div>
          )}
          {step === 1 && (
            <div className="grid gap-2">
              <Label htmlFor="org-plan">Plan</Label>
              <Select value={plan} onValueChange={setPlan}>
                <SelectTrigger id="org-plan" className="w-full">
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
                Its limits come from the plan. A Stripe plan's owner subscribes from the
                organization's Billing page; a manual plan is invoiced by sales.
              </p>
            </div>
          )}
          {step === 2 && (
            <div className="grid gap-2">
              <Label htmlFor="org-owner">Owner's email</Label>
              <Input
                id="org-owner"
                type="email"
                value={owner}
                onChange={(e) => setOwner(e.target.value)}
                required
              />
              <p className="text-xs text-muted-foreground">
                {name} at {slug} on the {planOptions.find((p) => p.value === plan)?.label} plan.
              </p>
            </div>
          )}
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            {step > 0 && (
              <Button variant="outline" onClick={() => setStep(step - 1)}>
                Back
              </Button>
            )}
            <Button type="submit" disabled={!canNext || create.isPending}>
              {create.isPending && <Loader2 className="animate-spin" />}
              {step < 2 ? "Next" : "Create and invite"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function OrgsPage() {
  const { data: me } = useMe();
  const navigate = useNavigate();
  const [status, setStatus] = useState("");
  const [creating, setCreating] = useQueryFlag("new");
  const orgs = useOrgs("", status);

  const columns = useMemo<ColumnDef<PlatformOrg, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ row }) => (
          <div className="grid">
            <span className="font-medium">{row.original.name}</span>
            <span className="font-mono text-xs text-muted-foreground">{row.original.slug}</span>
          </div>
        ),
      },
      { accessorKey: "slug", header: "Address", enableHiding: true },
      {
        accessorKey: "plan",
        header: "Plan",
        cell: ({ getValue }) => <span className="capitalize">{getValue<string>()}</span>,
      },
      {
        id: "status",
        header: "Status",
        accessorFn: (o) => (o.deleted_at ? "deleted" : o.status),
        filterFn: "equalsString",
        cell: ({ getValue }) => <StatusBadge status={getValue<string>()} />,
      },
      {
        accessorKey: "mfa_required",
        header: "Two-step",
        cell: ({ getValue }) =>
          getValue<boolean>() ? (
            "Required"
          ) : (
            <span className="text-muted-foreground">Optional</span>
          ),
      },
      {
        accessorKey: "created_at",
        header: "Created",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground tabular-nums">
            {formatDate(getValue<string>())}
          </span>
        ),
      },
    ],
    [],
  );

  return (
    <>
      <PageHeader
        title="Organizations"
        description="Every customer on the platform."
        actions={
          isPlatformAdmin(me) && (
            <Button onClick={() => setCreating(true)}>
              <Plus /> New organization
            </Button>
          )
        }
      />
      <DataTable
        aria-label="Organizations"
        columns={columns}
        data={orgs.data}
        loading={orgs.isPending}
        searchPlaceholder="Search name or address"
        exportName="organizations"
        initialVisibility={{ slug: false }}
        onRowClick={(o) => navigate(`/orgs/${o.id}`)}
        getRowId={(o) => o.id}
        toolbar={
          <ToggleGroup
            type="single"
            value={status || "all"}
            onValueChange={(v) => v && setStatus(v === "all" ? "" : v)}
            aria-label="Status"
          >
            <ToggleGroupItem value="all">All</ToggleGroupItem>
            <ToggleGroupItem value="active">Active</ToggleGroupItem>
            <ToggleGroupItem value="suspended">Suspended</ToggleGroupItem>
            <ToggleGroupItem value="deleted">Deleted</ToggleGroupItem>
          </ToggleGroup>
        }
        empty={
          <EmptyState
            icon={Building2}
            title={status ? "No organizations here" : "No organizations yet"}
            description={
              isPlatformAdmin(me)
                ? "Create the first one; its owner gets an invitation."
                : undefined
            }
          />
        }
      />
      <CreateOrgDialog open={creating} onOpenChange={setCreating} />
    </>
  );
}
