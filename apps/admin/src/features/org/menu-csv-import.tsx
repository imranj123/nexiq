import { useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { ApiError, client, unwrap } from "@/api/client";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Textarea } from "@/components/ui/textarea";
import { byVersion, ok, useMenus, useWrite } from "./queries";
import type { Schemas } from "@/api/client";

type ImportResult = Schemas["MenuCSVImportResult"];

export const MENU_CSV_TEMPLATE =
  "\uFEFFCategory,Item Name,Description,Price,Image,Video,Available\n" +
  "Starters,Soup of the Day,Chef soup,6.50,, ,yes\n";

export function MenuCsvImportCard({
  menuId: fixedMenuId,
  onImported,
}: {
  menuId?: string;
  onImported?: () => void;
} = {}) {
  const navigate = useNavigate();
  const menus = useMenus();
  const [chosenMenuId, setMenuId] = useState("");
  const menuId = fixedMenuId || chosenMenuId;
  const [currency, setCurrency] = useState("GBP");
  const [csv, setCsv] = useState("");
  const [preview, setPreview] = useState<ImportResult | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const selected = useMemo(() => menus.data?.find((m) => m.id === menuId), [menus.data, menuId]);

  const run = (dryRun: boolean) => {
    if (!menuId || !csv.trim()) throw new Error("Choose a menu and CSV first.");
    const headers = selected ? byVersion(selected) : {};
    return unwrap(
      client.POST("/v1/menus/{id}/import-csv", {
        ...headers,
        params: { path: { id: menuId } },
        body: { csv, currency: currency.trim() || undefined, dry_run: dryRun },
      }),
    );
  };

  const check = useWrite(() => run(true), [], "");
  const apply = useWrite(
    () => run(false),
    [ok.menus, ok.menu(menuId), ok.products],
    "Imported into draft menu",
  );

  const onFile = (file: File | undefined) => {
    if (!file) return;
    file.text().then((text) => {
      setCsv(text);
      setPreview(null);
    });
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>CSV menu import</CardTitle>
        <CardDescription>
          Loads categories and products into a draft menu. Nothing is published until you publish
          the menu.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        <div className="grid gap-2 sm:grid-cols-2">
          {!fixedMenuId ? (
            <div className="grid gap-2">
              <Label htmlFor="csv-menu">Menu</Label>
              <Select value={menuId} onValueChange={setMenuId}>
                <SelectTrigger id="csv-menu">
                  <SelectValue placeholder="Choose a menu" />
                </SelectTrigger>
                <SelectContent>
                  {(menus.data ?? []).map((m) => (
                    <SelectItem key={m.id} value={m.id}>
                      {m.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          ) : null}
          <div className="grid gap-2">
            <Label htmlFor="csv-currency">Currency for new items</Label>
            <Input
              id="csv-currency"
              value={currency}
              onChange={(e) => setCurrency(e.target.value.toUpperCase())}
              maxLength={3}
            />
          </div>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="csv-file">Spreadsheet</Label>
          <Input
            id="csv-file"
            ref={fileRef}
            type="file"
            accept=".csv,text/csv"
            onChange={(e) => onFile(e.target.files?.[0])}
          />
          <Button
            type="button"
            variant="link"
            className="justify-start px-0"
            onClick={() => setCsv(MENU_CSV_TEMPLATE)}
          >
            Download template
          </Button>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="csv-text">Or paste CSV</Label>
          <Textarea
            id="csv-text"
            value={csv}
            rows={8}
            className="font-mono text-xs"
            onChange={(e) => {
              setCsv(e.target.value);
              setPreview(null);
            }}
          />
        </div>
        {preview && (
          <Alert variant={preview.ok ? "default" : "destructive"}>
            <AlertTitle>{preview.ok ? "Ready to import" : "Fix these rows first"}</AlertTitle>
            <AlertDescription className="grid gap-1">
              <span>
                {preview.valid_rows} valid row(s), {preview.sections} section(s)
                {preview.invalid_rows ? `, ${preview.invalid_rows} invalid` : ""}
              </span>
              {(preview.errors ?? []).slice(0, 8).map((e) => (
                <span key={`${e.row}-${e.message}`}>
                  Row {e.row}: {e.message}
                </span>
              ))}
            </AlertDescription>
          </Alert>
        )}
        {(check.error || apply.error) && (
          <Alert variant="destructive">
            <AlertDescription>
              {check.error instanceof ApiError
                ? check.error.message
                : apply.error instanceof ApiError
                  ? apply.error.message
                  : "Import failed"}
            </AlertDescription>
          </Alert>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={!menuId || !csv.trim() || check.isPending}
            onClick={() =>
              check.mutate(undefined, {
                onSuccess: (r) => setPreview(r),
              })
            }
          >
            Check rows
          </Button>
          <Button
            type="button"
            disabled={!menuId || !csv.trim() || !preview?.ok || apply.isPending}
            onClick={() =>
              apply.mutate(undefined, {
                onSuccess: (r) => {
                  setPreview(r);
                  onImported?.();
                  if (!fixedMenuId && r.menu?.id) navigate(`/menu/${r.menu.id}`);
                },
              })
            }
          >
            Import to draft
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
