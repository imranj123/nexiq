import type { ColumnDef } from "@tanstack/react-table";
import {
  Clock,
  CloudSun,
  Globe,
  MoreHorizontal,
  Pencil,
  Plus,
  Puzzle,
  Rss,
  Trash2,
  Type,
  UtensilsCrossed,
} from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { client, unwrap } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { formatRelative } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import {
  ok,
  useMenus,
  useWidgets,
  useWrite,
  type Widget,
  byVersion,
  type Versioned,
} from "./queries";

type WidgetType = Widget["type"];

const TYPES: Record<WidgetType, { label: string; icon: typeof Clock; hint: string }> = {
  clock: { label: "Clock", icon: Clock, hint: "The venue's local time" },
  weather: { label: "Weather", icon: CloudSun, hint: "Conditions for a place" },
  rss: { label: "News feed", icon: Rss, hint: "Headlines from an RSS feed" },
  text: { label: "Text", icon: Type, hint: "A message you write" },
  webpage: { label: "Web page", icon: Globe, hint: "A page shown in a frame" },
  menu: { label: "Menu", icon: UtensilsCrossed, hint: "A published menu board" },
};

function summary(w: Widget): string {
  const c = (w.config ?? {}) as Record<string, unknown>;
  if (w.type === "text") return String(c.text ?? "");
  if (w.type === "weather") return String(c.location ?? "");
  if (w.type === "clock") return String(c.timezone ?? "Screen's time zone");
  if (w.type === "menu") return "Menu board";
  return String(c.url ?? "");
}

function WidgetDialog({
  widget,
  open,
  onOpenChange,
}: {
  widget?: Widget;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const c = (widget?.config ?? {}) as Record<string, unknown>;
  const [name, setName] = useState(widget?.name ?? "");
  const [type, setType] = useState<WidgetType>(widget?.type ?? "clock");
  const [text, setText] = useState(String(c.text ?? ""));
  const [url, setUrl] = useState(String(c.url ?? ""));
  const [location, setLocation] = useState(String(c.location ?? ""));
  const [timezone, setTimezone] = useState(String(c.timezone ?? ""));
  const [menuId, setMenuId] = useState(String(c.menu_id ?? ""));
  const menus = useMenus();
  const config = (): Record<string, unknown> => {
    switch (type) {
      case "text":
        return { text: text.trim() };
      case "rss":
      case "webpage":
        return { url: url.trim() };
      case "weather":
        return { location: location.trim() };
      case "menu":
        return { menu_id: menuId };
      default:
        return timezone.trim() ? { timezone: timezone.trim() } : {};
    }
  };
  const save = useWrite(
    () =>
      widget
        ? unwrap(
            client.PATCH("/v1/widgets/{id}", {
              ...byVersion(widget),
              body: { name: name.trim(), type, config: config() },
            }),
          )
        : unwrap(
            client.POST("/v1/widgets", { body: { name: name.trim(), type, config: config() } }),
          ),
    [ok.widgets],
    widget ? "Saved" : "Widget created",
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(undefined, { onSuccess: () => onOpenChange(false) });
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form className="grid gap-4" onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>{widget ? "Edit widget" : "New widget"}</DialogTitle>
            <DialogDescription>Live content for a layout zone.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label htmlFor="widget-name">Name</Label>
              <Input
                id="widget-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={200}
                required
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="widget-type">Type</Label>
              <Select value={type} onValueChange={(v) => setType(v as WidgetType)}>
                <SelectTrigger id="widget-type" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {(Object.keys(TYPES) as WidgetType[]).map((t) => (
                    <SelectItem key={t} value={t}>
                      {TYPES[t].label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <p className="text-sm text-muted-foreground">{TYPES[type].hint}.</p>
          {type === "text" && (
            <div className="grid gap-2">
              <Label htmlFor="widget-text">Message</Label>
              <Textarea
                id="widget-text"
                value={text}
                onChange={(e) => setText(e.target.value)}
                maxLength={2000}
                required
              />
            </div>
          )}
          {(type === "rss" || type === "webpage") && (
            <div className="grid gap-2">
              <Label htmlFor="widget-url">{type === "rss" ? "Feed URL" : "Page URL"}</Label>
              <Input
                id="widget-url"
                type="url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://"
                required
              />
            </div>
          )}
          {type === "weather" && (
            <div className="grid gap-2">
              <Label htmlFor="widget-location">Place</Label>
              <Input
                id="widget-location"
                value={location}
                onChange={(e) => setLocation(e.target.value)}
                placeholder="City or postcode"
                required
              />
            </div>
          )}
          {type === "menu" && (
            <div className="grid gap-2">
              <Label htmlFor="widget-menu">Menu</Label>
              <Select
                value={menuId || "none"}
                onValueChange={(v) => setMenuId(v === "none" ? "" : v)}
              >
                <SelectTrigger id="widget-menu" className="w-full">
                  <SelectValue placeholder="Choose a menu" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">Choose a menu</SelectItem>
                  {(menus.data ?? []).map((m) => (
                    <SelectItem key={m.id} value={m.id}>
                      {m.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}
          {type === "clock" && (
            <div className="grid gap-2">
              <Label htmlFor="widget-tz">Time zone (optional)</Label>
              <Input
                id="widget-tz"
                value={timezone}
                onChange={(e) => setTimezone(e.target.value)}
                placeholder="Europe/London"
              />
            </div>
          )}
          <DialogFooter>
            <Button type="submit" disabled={save.isPending}>
              {widget ? "Save" : "Create"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function WidgetsPage() {
  const { data: me } = useMe();
  const edit = can(me, "editor");
  const widgets = useWidgets();
  const [editing, setEditing] = useState<Widget | "new" | null>(null);
  const [deleting, setDeleting] = useState<Widget | null>(null);
  const remove = useWrite(
    (v: Versioned) => unwrap(client.DELETE("/v1/widgets/{id}", byVersion(v))),
    [ok.widgets],
    "Deleted",
  );
  const columns = useMemo<ColumnDef<Widget, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ row }) => {
          const Icon = TYPES[row.original.type]?.icon ?? Puzzle;
          return (
            <span className="flex items-center gap-3">
              <span className="flex size-8 items-center justify-center rounded-lg bg-primary/10 text-primary">
                <Icon className="size-4" />
              </span>
              <span className="font-medium">{row.original.name}</span>
            </span>
          );
        },
      },
      {
        accessorKey: "type",
        header: "Type",
        filterFn: "equalsString",
        cell: ({ getValue }) => TYPES[getValue<WidgetType>()]?.label ?? getValue<string>(),
      },
      {
        id: "summary",
        header: "Shows",
        accessorFn: summary,
        cell: ({ getValue }) => (
          <span className="block max-w-80 truncate text-muted-foreground">
            {getValue<string>()}
          </span>
        ),
      },
      {
        accessorKey: "updated_at",
        header: "Updated",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground">{formatRelative(getValue<string>())}</span>
        ),
      },
      ...(edit
        ? [
            {
              id: "actions",
              header: "",
              enableSorting: false,
              cell: ({ row }) => (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Actions for ${row.original.name}`}
                    >
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onSelect={() => setEditing(row.original)}>
                      <Pencil /> Edit
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      variant="destructive"
                      onSelect={() => setDeleting(row.original)}
                    >
                      <Trash2 /> Delete
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              ),
            } as ColumnDef<Widget, unknown>,
          ]
        : []),
    ],
    [edit],
  );
  return (
    <>
      <PageHeader
        title="Widgets"
        description="Clocks, weather, feeds and messages for layout zones."
        actions={
          edit && (
            <Button onClick={() => setEditing("new")}>
              <Plus /> New widget
            </Button>
          )
        }
      />
      <DataTable
        aria-label="Widgets"
        columns={columns}
        data={widgets.data}
        loading={widgets.isPending}
        searchPlaceholder="Search widgets"
        facets={[
          {
            column: "type",
            label: "Types",
            options: (Object.keys(TYPES) as WidgetType[]).map((t) => ({
              value: t,
              label: TYPES[t].label,
            })),
          },
        ]}
        onRowClick={edit ? (w) => setEditing(w) : undefined}
        empty={
          <EmptyState
            icon={Puzzle}
            title="No widgets yet"
            description="Add a clock or a message, then place it in a layout zone."
          />
        }
      />
      {editing && (
        <WidgetDialog
          key={editing === "new" ? "new" : editing.id}
          widget={editing === "new" ? undefined : editing}
          open
          onOpenChange={(o) => !o && setEditing(null)}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => {
          if (o) return;
          setDeleting(null);
          remove.reset();
        }}
        error={remove.error}
        title={`Delete ${deleting?.name}?`}
        description="Layout zones showing it go blank."
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          deleting && remove.mutate(deleting, { onSuccess: () => setDeleting(null) })
        }
      />
    </>
  );
}
