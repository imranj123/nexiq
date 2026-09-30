import type { ColumnDef } from "@tanstack/react-table";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DataTable } from "./data-table";

interface Row {
  id: string;
  name: string;
  kind: string;
}

const columns: ColumnDef<Row, unknown>[] = [
  { accessorKey: "name", header: "Name" },
  { accessorKey: "kind", header: "Kind", filterFn: "equalsString" },
];

const rows: Row[] = [
  { id: "1", name: "Lobby", kind: "screen" },
  { id: "2", name: "Menu board", kind: "screen" },
  { id: "3", name: "Weather", kind: "widget" },
];

function names() {
  const body = screen.getAllByRole("rowgroup")[1];
  return within(body)
    .getAllByRole("row")
    .map((r) => within(r).getAllByRole("cell")[0].textContent);
}

describe("DataTable", () => {
  it("searches across columns", async () => {
    const user = userEvent.setup();
    render(
      <DataTable aria-label="Things" columns={columns} data={rows} searchPlaceholder="Search" />,
    );
    expect(names()).toEqual(["Lobby", "Menu board", "Weather"]);
    await user.type(screen.getByLabelText("Search"), "menu");
    expect(names()).toEqual(["Menu board"]);
  });

  it("filters by a facet", async () => {
    const user = userEvent.setup();
    render(
      <DataTable
        aria-label="Things"
        columns={columns}
        data={rows}
        facets={[
          {
            column: "kind",
            label: "Kinds",
            options: [
              { value: "screen", label: "Screen" },
              { value: "widget", label: "Widget" },
            ],
          },
        ]}
      />,
    );
    await user.click(screen.getByRole("combobox", { name: "Kinds" }));
    await user.click(await screen.findByRole("option", { name: "Widget" }));
    expect(names()).toEqual(["Weather"]);
  });

  it("sorts when a header is pressed", async () => {
    const user = userEvent.setup();
    render(<DataTable aria-label="Things" columns={columns} data={rows} />);
    await user.click(screen.getByRole("button", { name: /Name/ }));
    await user.click(screen.getByRole("button", { name: /Name/ }));
    expect(names()).toEqual(["Weather", "Menu board", "Lobby"]);
    expect(screen.getByRole("columnheader", { name: /Name/ })).toHaveAttribute(
      "aria-sort",
      "descending",
    );
  });

  it("opens a row", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    render(<DataTable aria-label="Things" columns={columns} data={rows} onRowClick={open} />);
    await user.click(screen.getByText("Weather"));
    expect(open).toHaveBeenCalledWith(rows[2]);
  });

  it("shows the empty state", () => {
    render(
      <DataTable aria-label="Things" columns={columns} data={[]} empty={<p>Nothing yet</p>} />,
    );
    expect(screen.getByText("Nothing yet")).toBeInTheDocument();
  });
});
