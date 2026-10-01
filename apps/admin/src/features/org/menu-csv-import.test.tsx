import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { routes } from "@/entries/org/routes";
import { renderPage } from "@/test/render";
import { api, server } from "@/test/server";

describe("menu CSV import UI", () => {
  it("shows CSV import on the Import tab", async () => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
    server.use(
      api("get", "/v1/menus", {
        items: [
          {
            id: "mnu_1",
            name: "Lunch",
            status: "draft",
            version: 1,
            has_unpublished_changes: false,
            sections: [],
            style: { preset: "list" },
          },
        ],
      }),
      api("get", "/v1/products", { items: [] }),
    );
    renderPage(routes, "/menu");
    const user = userEvent.setup();
    await screen.findByRole("heading", { level: 1, name: "Menu" }, { timeout: 5000 });
    await user.click(await screen.findByRole("tab", { name: /Import menu/i }));
    expect(await screen.findByText("CSV menu import")).toBeVisible();
    delete window.__NEXIQ__;
  });
});
