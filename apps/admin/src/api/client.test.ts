import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

type Api = typeof import("./client");

function json(status: number, body: unknown, type = "application/json"): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": type } });
}

describe("api client", () => {
  let api: Api;
  let requests: Request[];
  let replies: Response[];

  beforeEach(async () => {
    requests = [];
    replies = [];
    vi.stubEnv("VITE_API_URL", "http://cloud.test");
    vi.stubGlobal(
      "fetch",
      vi.fn(async (req: Request) => {
        requests.push(req);
        const next = replies.shift();
        if (!next) throw new Error("unexpected request " + req.url);
        return next;
      }),
    );
    vi.resetModules();
    api = await import("./client");
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("relies on the session cookie and marks requests for the CSRF check", async () => {
    replies.push(json(200, { id: "dev_1", name: "Lobby" }));
    const device = await api.unwrap(
      api.client.GET("/v1/devices/{id}", { params: { path: { id: "dev_1" } } }),
    );
    expect(device.name).toBe("Lobby");
    expect(requests[0].url).toBe("http://cloud.test/v1/devices/dev_1");
    expect(requests[0].credentials).toBe("same-origin");
    expect(requests[0].headers.get("X-Requested-With")).toBe("nexiq");
    expect(requests[0].headers.get("Authorization")).toBeNull();
  });

  it("turns problem documents into ApiErrors with field errors", async () => {
    replies.push(
      json(
        422,
        {
          status: 422,
          title: "Unprocessable Entity",
          code: "validation_failed",
          detail: "The request is invalid.",
          request_id: "req_1",
          errors: [{ location: "body.name", message: "expected length >= 1" }],
        },
        "application/problem+json",
      ),
    );
    const err = await api
      .unwrap(api.client.POST("/v1/playlists", { body: { name: "" } }))
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(api.ApiError);
    expect(err).toMatchObject({ status: 422, code: "validation_failed", requestId: "req_1" });
    expect((err as InstanceType<Api["ApiError"]>).fieldErrors()).toEqual({
      name: "expected length >= 1",
    });
  });

  it("follows cursors to the end of a collection", async () => {
    replies.push(json(200, { items: [{ id: "pl_1" }], next_cursor: "c1" }));
    replies.push(json(200, { items: [{ id: "pl_2" }] }));
    const list = await api.all((cursor) =>
      api.client.GET("/v1/playlists", { params: { query: { cursor } } }),
    );
    expect(list.map((p) => p.id)).toEqual(["pl_1", "pl_2"]);
    expect(new URL(requests[1].url).searchParams.get("cursor")).toBe("c1");
  });

  it("reports a session that ended, but not a failed sign-in", async () => {
    const ended = vi.fn();
    api.onUnauthorized(ended);
    const unauthorized = () =>
      json(
        401,
        { status: 401, title: "Unauthorized", code: "unauthorized" },
        "application/problem+json",
      );
    replies.push(unauthorized());
    await expect(
      api.unwrap(
        api.client.POST("/v1/auth/login", { body: { email: "a@acme.test", password: "x" } }),
      ),
    ).rejects.toMatchObject({ status: 401 });
    expect(ended).not.toHaveBeenCalled();
    replies.push(unauthorized());
    await expect(api.unwrap(api.client.GET("/v1/me"))).rejects.toBeInstanceOf(api.ApiError);
    expect(ended).toHaveBeenCalledOnce();
  });
});
