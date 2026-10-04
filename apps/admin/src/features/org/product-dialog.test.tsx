import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { makeQueryClient } from "@/api/query";
import { TooltipProvider } from "@/components/ui/tooltip";
import { API, api, server } from "@/test/server";
import { ProductDialog } from "./menus";
import type { Product } from "./queries";
import { http, HttpResponse } from "msw";

const base: Product = {
  id: "prd_1",
  name: "Beef Burger",
  price_cents: 99000,
  currency: "LKR",
  sold_out: false,
  version: 3,
} as Product;

function renderDialog(product?: Product) {
  const client = makeQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  return render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <ProductDialog
          product={product}
          products={[product ?? base]}
          open
          onOpenChange={() => {}}
        />
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

describe("ProductDialog sold out", () => {
  it("toggles sold out on and off before save", async () => {
    const user = userEvent.setup();
    renderDialog(base);
    const toggle = screen.getByRole("switch", { name: "Sold out" });
    expect(toggle).not.toBeChecked();
    await user.click(toggle);
    expect(toggle).toBeChecked();
    await user.click(toggle);
    expect(toggle).not.toBeChecked();
  });

  it("sends sold_out in PATCH body when saving", async () => {
    const user = userEvent.setup();
    let patchBody: { sold_out?: boolean } | undefined;
    server.use(
      api("get", "/v1/media", { items: [] }),
      http.patch(`${API}/v1/products/:id`, async ({ request }) => {
        patchBody = (await request.json()) as { sold_out?: boolean };
        return HttpResponse.json({ ...base, sold_out: true, version: 4 });
      }),
    );
    renderDialog(base);
    await user.click(screen.getByRole("switch", { name: "Sold out" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(patchBody?.sold_out).toBe(true));
  });
});
