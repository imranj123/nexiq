import {
  flexRender,
  getCoreRowModel,
  getFilteredRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type SortingState,
  type VisibilityState,
} from "@tanstack/react-table";
import { ArrowDown, ArrowUp, ArrowUpDown, Download, Search, Settings2 } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import { EmptyState } from "@/components/empty-state";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { download, toCSV } from "@/lib/csv";
import { cn } from "@/lib/utils";

export interface FacetFilter {
  /** The column whose values are filtered. */
  column: string;
  label: string;
  options: { value: string; label: string }[];
}

interface DataTableProps<T> {
  columns: ColumnDef<T, unknown>[];
  data: T[] | undefined;
  loading?: boolean;
  /** Placeholder for the search box; omit to hide it. */
  searchPlaceholder?: string;
  facets?: FacetFilter[];
  /** A CSV file name; shows the export button. Exports the filtered rows. */
  exportName?: string;
  onRowClick?: (row: T) => void;
  getRowId?: (row: T) => string;
  empty?: ReactNode;
  toolbar?: ReactNode;
  footer?: ReactNode;
  pageSize?: number;
  initialSorting?: SortingState;
  initialVisibility?: VisibilityState;
  "aria-label"?: string;
}

const ALL = "__all__";

/**
 * The consoles' tables: search, facet filters, sorting, column visibility,
 * pagination and CSV export over rows already loaded.
 */
export function DataTable<T>({
  columns,
  data,
  loading,
  searchPlaceholder,
  facets,
  exportName,
  onRowClick,
  getRowId,
  empty,
  toolbar,
  footer,
  pageSize = 25,
  initialSorting = [],
  initialVisibility = {},
  "aria-label": ariaLabel,
}: DataTableProps<T>) {
  const [sorting, setSorting] = useState<SortingState>(initialSorting);
  const [visibility, setVisibility] = useState<VisibilityState>(initialVisibility);
  const [globalFilter, setGlobalFilter] = useState("");
  const [facetValues, setFacetValues] = useState<Record<string, string>>({});

  const columnFilters = useMemo(
    () =>
      Object.entries(facetValues)
        .filter(([, v]) => v && v !== ALL)
        .map(([id, value]) => ({ id, value })),
    [facetValues],
  );

  const rows = useMemo(() => data ?? [], [data]);
  // TanStack Table returns functions React Compiler can't memoise safely.
  // eslint-disable-next-line react-hooks/incompatible-library
  const table = useReactTable({
    data: rows,
    columns,
    getRowId,
    state: { sorting, columnVisibility: visibility, globalFilter, columnFilters },
    onSortingChange: setSorting,
    onColumnVisibilityChange: setVisibility,
    onGlobalFilterChange: setGlobalFilter,
    globalFilterFn: "includesString",
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    initialState: { pagination: { pageSize } },
  });

  function exportCSV() {
    const cols = table
      .getVisibleLeafColumns()
      .filter((c) => c.id !== "actions" && c.id !== "select" && c.accessorFn);
    const csv = toCSV(
      table.getFilteredRowModel().rows,
      cols.map((c) => ({
        header: typeof c.columnDef.header === "string" ? c.columnDef.header : c.id,
        value: (row) => row.getValue(c.id),
      })),
    );
    download(`${exportName}-${new Date().toISOString().slice(0, 10)}.csv`, csv);
  }

  const hideable = table
    .getAllLeafColumns()
    .filter((c) => c.getCanHide() && typeof c.columnDef.header === "string");
  const visibleRows = table.getRowModel().rows;
  const filtered = table.getFilteredRowModel().rows.length;
  const pageCount = table.getPageCount();

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        {searchPlaceholder && (
          <div className="relative w-full sm:w-64">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              value={globalFilter}
              onChange={(e) => setGlobalFilter(e.target.value)}
              placeholder={searchPlaceholder}
              aria-label={searchPlaceholder}
              className="pl-9"
            />
          </div>
        )}
        {facets?.map((f) => (
          <Select
            key={f.column}
            value={facetValues[f.column] ?? ALL}
            onValueChange={(v) => setFacetValues((cur) => ({ ...cur, [f.column]: v }))}
          >
            <SelectTrigger size="sm" aria-label={f.label} className="h-9">
              <SelectValue placeholder={f.label} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>All {f.label.toLowerCase()}</SelectItem>
              {f.options.map((o) => (
                <SelectItem key={o.value} value={o.value}>
                  {o.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ))}
        {toolbar}
        <div className="ml-auto flex items-center gap-2">
          {exportName && (
            <Button variant="outline" size="sm" onClick={exportCSV} disabled={!filtered}>
              <Download /> Export
            </Button>
          )}
          {hideable.length > 2 && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm">
                  <Settings2 /> Columns
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>Show columns</DropdownMenuLabel>
                <DropdownMenuSeparator />
                {hideable.map((c) => (
                  <DropdownMenuCheckboxItem
                    key={c.id}
                    checked={c.getIsVisible()}
                    onCheckedChange={(v) => c.toggleVisibility(!!v)}
                  >
                    {String(c.columnDef.header)}
                  </DropdownMenuCheckboxItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </div>

      <div className="overflow-hidden rounded-2xl border bg-card">
        <Table aria-label={ariaLabel}>
          <TableHeader>
            {table.getHeaderGroups().map((hg) => (
              <TableRow key={hg.id} className="hover:bg-transparent">
                {hg.headers.map((h) => {
                  const sort = h.column.getCanSort() ? h.column.getIsSorted() : null;
                  return (
                    <TableHead
                      key={h.id}
                      aria-sort={
                        sort === "asc" ? "ascending" : sort === "desc" ? "descending" : undefined
                      }
                    >
                      {h.isPlaceholder ? null : h.column.getCanSort() ? (
                        <button
                          type="button"
                          className="-ml-1 inline-flex items-center gap-1 rounded px-1 uppercase hover:text-foreground"
                          onClick={h.column.getToggleSortingHandler()}
                        >
                          {flexRender(h.column.columnDef.header, h.getContext())}
                          {sort === "asc" ? (
                            <ArrowUp className="size-3" />
                          ) : sort === "desc" ? (
                            <ArrowDown className="size-3" />
                          ) : (
                            <ArrowUpDown className="size-3 opacity-40" />
                          )}
                        </button>
                      ) : (
                        flexRender(h.column.columnDef.header, h.getContext())
                      )}
                    </TableHead>
                  );
                })}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {loading && !data ? (
              Array.from({ length: 5 }, (_, i) => (
                <TableRow key={i}>
                  {table.getVisibleLeafColumns().map((c) => (
                    <TableCell key={c.id}>
                      <Skeleton className="h-4 w-full max-w-40" />
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : visibleRows.length ? (
              visibleRows.map((row) => (
                <TableRow
                  key={row.id}
                  className={cn(onRowClick && "cursor-pointer active:bg-muted active:duration-0")}
                  onClick={
                    onRowClick
                      ? (e) => {
                          // Buttons and links inside the row act on their own.
                          if (
                            (e.target as HTMLElement).closest("button, a, [role=menuitem], input")
                          )
                            return;
                          onRowClick(row.original);
                        }
                      : undefined
                  }
                >
                  {row.getVisibleCells().map((cell) => (
                    <TableCell key={cell.id}>
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={table.getVisibleLeafColumns().length} className="p-4">
                  {empty ?? (
                    <EmptyState
                      title={
                        globalFilter || columnFilters.length
                          ? "Nothing matches"
                          : "Nothing here yet"
                      }
                    />
                  )}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      {(pageCount > 1 || footer) && (
        <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
          <span className="tabular-nums">
            {filtered} {filtered === 1 ? "row" : "rows"}
          </span>
          <div className="flex items-center gap-2">
            {footer}
            {pageCount > 1 && (
              <>
                <span className="tabular-nums">
                  Page {table.getState().pagination.pageIndex + 1} of {pageCount}
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => table.previousPage()}
                  disabled={!table.getCanPreviousPage()}
                >
                  Previous
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => table.nextPage()}
                  disabled={!table.getCanNextPage()}
                >
                  Next
                </Button>
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
