import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import type { Schemas } from "@/api/client";
import { renderPage } from "@/test/render";
import { API, api, server } from "@/test/server";
import { MenuEditorPage } from "./menus";
import { publishable } from "./queries";

type Menu = Schemas["Menu"];
type Product = Schemas["Product"];

const emptyMenu: Menu = {
  id: "menu_empty",
  name: "Test Restaurant Menu",
  status: "draft",
  has_unpublished_changes: false,
  version: 1,
  sections: [],
  style: { preset: "list" },
} as Menu;

const biryani: Product = {
  id: "prd_biryani",
  name: "Chicken Biryani",
  price_cents: 185_000,
  currency: "LKR",
  sold_out: false,
  version: 1,
} as Product;

describe("menu editor workflow", () => {
  it("renders an empty draft menu without demo Lunch/Cheese Burger content", async () => {
    server.use(
      api("get", "/v1/products", { items: [biryani] }),
      api("get", "/v1/menus/{id}", emptyMenu),
    );
    renderPage([{ path: "/menu/:id", element: <MenuEditorPage /> }], "/menu/menu_empty");
    await waitFor(() => {
      expect(screen.getByText(/Menu: Test Restaurant Menu/i)).toBeInTheDocument();
    });
    expect(screen.getByText("Your menu is empty")).toBeInTheDocument();
    expect(screen.queryByText(/Cheese Burger/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/£12/)).not.toBeInTheDocument();
  });

  it("keeps save disabled until the draft changes and publish requires a publishable state", async () => {
    server.use(api("get", "/v1/menus/{id}", emptyMenu), api("get", "/v1/products", { items: [] }));
    renderPage([{ path: "/menu/:id", element: <MenuEditorPage /> }], "/menu/menu_empty");
    await waitFor(() =>
      expect(screen.getByRole("button", { name: /Save changes/i })).toBeDisabled(),
    );
    expect(publishable(emptyMenu, false)).toBe(true);
    expect(
      publishable({ ...emptyMenu, status: "published", has_unpublished_changes: false }, false),
    ).toBe(false);
  });

  it("PATCHes the menu on save without calling publish", async () => {
    const user = userEvent.setup();
    const patchCalls: Request[] = [];
    server.use(
      api("get", "/v1/menus/{id}", emptyMenu),
      api("get", "/v1/products", { items: [] }),
      http.patch(`${API}/v1/menus/:id`, async ({ request }) => {
        patchCalls.push(request);
        return HttpResponse.json({
          ...emptyMenu,
          version: 2,
          sections: [{ name: "Mains", items: [] }],
        });
      }),
    );
    renderPage([{ path: "/menu/:id", element: <MenuEditorPage /> }], "/menu/menu_empty");
    await waitFor(() => expect(screen.getByRole("button", { name: /Add section/i })).toBeEnabled());
    await user.click(screen.getByRole("button", { name: /Add section/i }));
    await user.click(screen.getByRole("button", { name: /Save changes/i }));
    await waitFor(() => expect(patchCalls.length).toBe(1));
    expect(patchCalls[0]?.method).toBe("PATCH");
  });

  it("links Go Live to the existing screen assignment route", async () => {
    server.use(api("get", "/v1/menus/{id}", emptyMenu), api("get", "/v1/products", { items: [] }));
    renderPage([{ path: "/menu/:id", element: <MenuEditorPage /> }], "/menu/menu_empty");
    await waitFor(() => screen.getByRole("link", { name: /Go Live/i }));
    expect(screen.getByRole("link", { name: /Go Live/i })).toHaveAttribute(
      "href",
      "/menu/menu_empty/screens",
    );
  });

  it("imports CSV into multiple categories and shows category tabs", async () => {
    const user = userEvent.setup();
    const pizza = { ...biryani, id: "p2", name: "Margherita" };
    const burger = { ...biryani, id: "p1", name: "Beef Burger" };
    let menuState = emptyMenu;
    server.use(
      api("get", "/v1/menus/{id}", () => menuState),
      api("get", "/v1/menus", () => ({ items: [menuState] })),
      api("get", "/v1/products", { items: [burger, pizza] }),
      api("post", "/v1/menus/{id}/import-csv", async (req) => {
        const body = (await req.json()) as { dry_run?: boolean };
        if (body.dry_run) {
          return {
            dry_run: true,
            ok: true,
            valid_rows: 2,
            invalid_rows: 0,
            sections: 2,
            products_created: 2,
            products_updated: 0,
            errors: [],
          };
        }
        menuState = {
          ...emptyMenu,
          sections: [
            { name: "Burgers", items: [{ product_id: "p1" }] },
            { name: "Pizzas", items: [{ product_id: "p2" }] },
          ],
        };
        return {
          dry_run: false,
          ok: true,
          valid_rows: 2,
          invalid_rows: 0,
          sections: 2,
          products_created: 2,
          products_updated: 0,
          menu: menuState,
        };
      }),
    );
    renderPage([{ path: "/menu/:id", element: <MenuEditorPage /> }], "/menu/menu_empty");
    await waitFor(() => screen.getByRole("button", { name: /Import CSV/i }));
    await user.click(screen.getByRole("button", { name: /Import CSV/i }));
    await user.type(
      screen.getByLabelText(/paste csv/i),
      "Category,Item Name,Description,Price\nBurgers,Beef Burger,,990\nPizzas,Margherita,,1100",
    );
    await user.click(screen.getByRole("button", { name: /Check rows/i }));
    await waitFor(() => screen.getByText(/Ready to import/i));
    await user.click(screen.getByRole("button", { name: /Import to draft/i }));
    await waitFor(() => screen.getByRole("tab", { name: "Burgers" }));
    await user.click(screen.getByRole("tab", { name: "Pizzas" }));
    expect(screen.queryByText("Beef Burger")).not.toBeInTheDocument();
  });

  it("imports CSV into the current menu draft when embedded in the editor", async () => {
    const user = userEvent.setup();
    let applied = false;
    server.use(
      api("get", "/v1/menus/{id}", emptyMenu),
      api("get", "/v1/menus", { items: [emptyMenu] }),
      api("get", "/v1/products", { items: [biryani] }),
      api("post", "/v1/menus/{id}/import-csv", async (req) => {
        const body = (await req.json()) as { dry_run?: boolean };
        if (body.dry_run) {
          return {
            dry_run: true,
            ok: true,
            valid_rows: 1,
            invalid_rows: 0,
            sections: 1,
            products_created: 1,
            products_updated: 0,
            errors: [],
          };
        }
        applied = true;
        return {
          dry_run: false,
          ok: true,
          valid_rows: 1,
          invalid_rows: 0,
          sections: 1,
          products_created: 1,
          products_updated: 0,
          menu: {
            ...emptyMenu,
            sections: [{ name: "Main courses", items: [{ product_id: biryani.id }] }],
          },
        };
      }),
    );
    renderPage([{ path: "/menu/:id", element: <MenuEditorPage /> }], "/menu/menu_empty");
    await waitFor(() => screen.getByRole("button", { name: /Import CSV/i }));
    await user.click(screen.getByRole("button", { name: /Import CSV/i }));
    await user.clear(screen.getByLabelText(/paste csv/i));
    await user.type(
      screen.getByLabelText(/paste csv/i),
      "Category,Item Name,Description,Price\nMain courses,Chicken Biryani,,1850",
    );
    await user.click(screen.getByRole("button", { name: /Check rows/i }));
    await waitFor(() => screen.getByText(/Ready to import/i));
    await user.click(screen.getByRole("button", { name: /Import to draft/i }));
    await waitFor(() => expect(applied).toBe(true));
  });
});
