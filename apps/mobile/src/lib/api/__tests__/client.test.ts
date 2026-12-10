import { beforeEach, describe, expect, it, jest } from "@jest/globals";

jest.mock("expo-constants", () => ({
  __esModule: true,
  default: { expoConfig: { extra: { cloudApiUrl: "http://cloud.test" } } },
}));

const mockSecure = new Map<string, string>();
jest.mock("expo-secure-store", () => ({
  setItemAsync: async (k: string, v: string) => void mockSecure.set(k, v),
  getItemAsync: async (k: string) => mockSecure.get(k) ?? null,
  deleteItemAsync: async (k: string) => void mockSecure.delete(k),
}));

function json(
  status: number,
  body: unknown,
  type = "application/json",
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": type },
  });
}

let requests: Request[] = [];
// A reply is a response, or an error to throw as a dropped connection would.
let replies: (Response | Error)[] = [];

beforeEach(() => {
  requests = [];
  replies = [];
  mockSecure.clear();
  globalThis.fetch = jest.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const req = input instanceof Request ? input : new Request(input, init);
      requests.push(req);
      const next = replies.shift();
      if (!next) throw new Error("unexpected request " + req.url);
      if (next instanceof Error) throw next;
      return next;
    },
  ) as typeof fetch;
});

// The client captures fetch when it is created, so load it per test.
function load(): typeof import("../index") {
  let mod: typeof import("../index") | undefined;
  jest.isolateModules(() => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports -- isolateModules needs a synchronous require
    mod = require("../index");
  });
  return mod!;
}

describe("cloud client", () => {
  const user = {
    id: "u1",
    email: "a@acme.test",
    name: "A",
    email_verified: true,
    mfa_enabled: true,
  };
  const org = {
    id: "org_1",
    name: "Acme",
    slug: "acme",
    status: "active",
    mfa_required: false,
  };
  const signedIn = (token: string, scope: "account" | "org") =>
    json(200, {
      status: "signed_in",
      session: {
        token,
        scope,
        expires_at: "2026-12-01T00:00:00Z",
        user,
        ...(scope === "org" ? { org, role: "owner" } : {}),
      },
    });

  it("signs in to the account, then swaps its token for the organization's", async () => {
    const api = load();
    replies.push(json(200, { status: "mfa_required", challenge: "ch_1" }));
    const first = await api.login("a@acme.test", "pw");
    expect(first).toMatchObject({ status: "mfa_required", challenge: "ch_1" });
    expect(api.getSession()).toBeNull();

    replies.push(signedIn("tok_account", "account"));
    await api.verifyMFA("ch_1", { code: "123456" });
    expect(api.getSession()).toMatchObject({
      token: "tok_account",
      scope: "account",
    });

    replies.push(signedIn("tok_org", "org"));
    replies.push(new Response(null, { status: 204 }));
    await api.chooseOrg("acme");
    expect(requests[2].headers.get("Authorization")).toBe("Bearer tok_account");
    expect(await requests[2].json()).toEqual({ org_slug: "acme" });
    expect(api.getSession()).toMatchObject({
      token: "tok_org",
      scope: "org",
      org: { slug: "acme" },
    });
    expect(JSON.parse(mockSecure.get("nexiq_session_v2")!).token).toBe(
      "tok_org",
    );

    // The account token it replaced is revoked.
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(new URL(requests[3].url).pathname).toBe("/v1/auth/logout");
    expect(requests[3].headers.get("Authorization")).toBe("Bearer tok_account");

    replies.push(
      json(200, {
        id: "u1",
        email: "a@acme.test",
        name: "A",
        scope: "org",
        workspaces: [],
      }),
    );
    await api.getMe();
    expect(requests[4].headers.get("Authorization")).toBe("Bearer tok_org");
    expect(requests[4].headers.get("X-Org-Slug")).toBeNull();
  });

  it("forgets a session the cloud rejects", async () => {
    const api = load();
    mockSecure.set(
      "nexiq_session_v2",
      JSON.stringify({ token: "tok_old", scope: "org", expires_at: "", user }),
    );
    expect(await api.loadSession()).toMatchObject({ token: "tok_old" });
    const ended = jest.fn();
    api.onUnauthorized(ended);
    replies.push(
      json(
        401,
        { status: 401, title: "Unauthorized" },
        "application/problem+json",
      ),
    );
    await expect(api.getMe()).rejects.toMatchObject({ status: 401 });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(api.getSession()).toBeNull();
    expect(mockSecure.has("nexiq_session_v2")).toBe(false);
    expect(ended).toHaveBeenCalled();
  });

  it("asks sessions from before organization sign-in to sign in again", async () => {
    const api = load();
    mockSecure.set("nexiq_token", "tok_legacy");
    mockSecure.set(
      "nexiq_session",
      JSON.stringify({ token: "tok_legacy", email: "a@acme.test" }),
    );
    expect(await api.loadSession()).toBeNull();
  });

  it("claims a screen without ever receiving its credential", async () => {
    const api = load();
    replies.push(json(200, { id: "pi_1", name: "Kitchen" }));
    const res = await api.claimDevice("482913", "Kitchen");
    expect(res).toEqual({ device: { id: "pi_1", name: "Kitchen" } });
    expect(await requests[0].json()).toEqual({
      pairing_code: "482913",
      name: "Kitchen",
    });
  });

  it("reports problems with their code and detail", async () => {
    const api = load();
    replies.push(
      json(
        409,
        {
          status: 409,
          title: "Conflict",
          code: "device_offline",
          detail: "The screen is not connected.",
        },
        "application/problem+json",
      ),
    );
    await expect(api.claimDevice("482913")).rejects.toMatchObject({
      name: "ApiError",
      status: 409,
      code: "device_offline",
      message: "The screen is not connected.",
    });
  });

  it("reads every page of a collection", async () => {
    const api = load();
    replies.push(json(200, { items: [{ id: "a" }], next_cursor: "c1" }));
    replies.push(json(200, { items: [{ id: "b" }] }));
    const devices = await api.listDevices({ online: true });
    expect(devices.map((d) => d.id)).toEqual(["a", "b"]);
    const second = new URL(requests[1].url);
    expect(second.searchParams.get("cursor")).toBe("c1");
    expect(second.searchParams.get("online")).toBe("true");
  });

  it("sends the version a change builds on, and names a conflict", async () => {
    const api = load();
    replies.push(
      json(
        412,
        {
          status: 412,
          title: "Precondition Failed",
          code: "version_conflict",
          detail: "Someone else changed it.",
        },
        "application/problem+json",
      ),
    );
    const err = await api
      .updateLayout("lay_1", { name: "Lobby" }, 4)
      .catch((e: unknown) => e);
    expect(requests[0].method).toBe("PATCH");
    expect(requests[0].headers.get("If-Match")).toBe('"4"');
    expect(api.isConflict(err)).toBe(true);

    replies.push(new Response(null, { status: 204 }));
    await api.deleteMedia("med_1");
    expect(requests[1].headers.get("If-Match")).toBeNull();
  });

  it("reads, changes, publishes and deletes a playlist against the version it saw", async () => {
    const api = load();
    const pl = {
      id: "pl_1",
      name: "Lobby",
      status: "draft",
      has_unpublished_changes: false,
      items: [],
      version: 3,
    };
    replies.push(json(200, pl));
    expect((await api.getPlaylist("pl_1")).version).toBe(3);
    expect(requests[0].method).toBe("GET");
    expect(new URL(requests[0].url).pathname).toBe("/v1/playlists/pl_1");

    replies.push(json(200, { ...pl, name: "Hall", version: 4 }));
    await api.updatePlaylist("pl_1", { name: "Hall", items: [] }, 3);
    expect(requests[1].method).toBe("PATCH");
    expect(requests[1].headers.get("If-Match")).toBe('"3"');
    expect(await requests[1].json()).toEqual({ name: "Hall", items: [] });

    replies.push(json(200, { ...pl, status: "published", version: 5 }));
    expect((await api.publishPlaylist("pl_1", 4)).status).toBe("published");
    expect(requests[2].method).toBe("POST");
    expect(new URL(requests[2].url).pathname).toBe(
      "/v1/playlists/pl_1/publish",
    );
    expect(requests[2].headers.get("If-Match")).toBe('"4"');

    replies.push(
      json(201, {
        id: "apr_1",
        resource_type: "playlist",
        resource_id: "pl_1",
        status: "pending",
      }),
    );
    await api.askToPublish("playlist", "pl_1", "For the lobby");
    expect(new URL(requests[3].url).pathname).toBe("/v1/approvals");
    expect(await requests[3].json()).toEqual({
      resource_type: "playlist",
      resource_id: "pl_1",
      note: "For the lobby",
    });

    replies.push(new Response(null, { status: 204 }));
    await api.deletePlaylist("pl_1", 5);
    expect(requests[4].method).toBe("DELETE");
    expect(requests[4].headers.get("If-Match")).toBe('"5"');
  });

  it("retries a create once, with the same key, when the network drops it", async () => {
    const api = load();
    replies.push(new TypeError("Network request failed"));
    replies.push(json(201, { id: "pl_1", name: "Lobby", items: [] }));
    const created = await api.createPlaylist("Lobby", []);
    expect(created.id).toBe("pl_1");
    expect(requests).toHaveLength(2);
    const key = requests[0].headers.get("Idempotency-Key");
    expect(key).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/,
    );
    expect(requests[1].headers.get("Idempotency-Key")).toBe(key);
    expect(await requests[1].json()).toEqual({ name: "Lobby", items: [] });

    // A second create gets a key of its own; a second drop is reported.
    replies.push(new TypeError("Network request failed"));
    replies.push(new TypeError("Network request failed"));
    await expect(api.createPlaylist("Again", [])).rejects.toBeInstanceOf(api.NetworkError);
    expect(requests).toHaveLength(4);
    expect(requests[2].headers.get("Idempotency-Key")).not.toBe(key);
  });

  it("never retries a read or a change without a key", async () => {
    const api = load();
    replies.push(new TypeError("Network request failed"));
    await expect(api.getMe()).rejects.toThrow("Can't reach NEXIQ");
    replies.push(new TypeError("Network request failed"));
    await expect(api.updateLayout("lay_1", { name: "x" })).rejects.toBeInstanceOf(api.NetworkError);
    expect(requests).toHaveLength(2);
  });
});

describe("screen setup API", () => {
  it("talks to the screen on its setup network, with the session", async () => {
    const api = load();
    replies.push(
      json(200, {
        device_id: "dev",
        name: "Lobby",
        version: "1",
        claimed: false,
        online: false,
        provision: { state: "idle" },
      }),
      json(200, { token: "sess", expires_at: "2030-01-01T00:00:00Z" }),
      json(200, {
        networks: [{ ssid: "Venue", signal: 80, security: "WPA2" }],
      }),
      json(202, { state: "connecting" }),
      json(200, { state: "failed", error: "wifi_join_failed" }),
    );
    expect((await api.getSetupInfo()).name).toBe("Lobby");
    expect((await api.openSetupSession("482910")).token).toBe("sess");
    expect(await api.listSetupNetworks("sess")).toHaveLength(1);
    expect(
      (
        await api.provisionScreen("sess", {
          wifi: { ssid: "Venue", psk: "pw" },
          claim_intent: "i",
        })
      ).state,
    ).toBe("connecting");
    expect((await api.getProvision("sess")).error).toBe("wifi_join_failed");
    expect(
      requests.map((r) => `${r.method} ${new URL(r.url).pathname}`),
    ).toEqual([
      "GET /v1/info",
      "POST /v1/session",
      "GET /v1/wifi/networks",
      "POST /v1/provision",
      "GET /v1/provision",
    ]);
    expect(
      requests.every((r) => r.url.startsWith("http://192.168.4.1:8080/")),
    ).toBe(true);
    expect(requests[2].headers.get("Authorization")).toBe("Bearer sess");
    expect(await requests[3].clone().json()).toEqual({
      wifi: { ssid: "Venue", psk: "pw" },
      claim_intent: "i",
    });
  });

  it("keeps offline management PINs on the authenticated local transport", async () => {
    const api = load();
    replies.push(new Response(null, { status: 204 }));
    await api.authorizeSetupManagement(
      "setup-session",
      {
        device_id: "dev",
        name: "Lobby",
        version: "1",
        claimed: true,
        online: false,
        provision: { state: "idle" },
        management: { required: true },
      },
      "24681357",
    );
    expect(requests).toHaveLength(1);
    expect(requests[0].url).toBe(
      "http://192.168.4.1:8080/v1/management/approve",
    );
    expect(requests[0].headers.get("Authorization")).toBe(
      "Bearer setup-session",
    );
    expect(await requests[0].clone().json()).toEqual({ pin: "24681357" });
  });

  it("uses a distinct signed owner proof to upgrade a setup session", async () => {
    const api = load();
    replies.push(
      json(200, { required: true, nonce: "A".repeat(43) }),
      json(200, {
        grant: "signed-owner-proof",
        expires_at: "2030-01-01T00:00:00Z",
      }),
      new Response(null, { status: 204 }),
    );
    await api.authorizeSetupManagement("setup-session", {
      device_id: "dev",
      name: "Lobby",
      version: "1",
      claimed: true,
      online: false,
      provision: { state: "idle" },
      management: { required: true },
    });
    expect(requests.map((r) => new URL(r.url).pathname)).toEqual([
      "/v1/management/challenge",
      "/v1/devices/dev/management-grants",
      "/v1/management/approve",
    ]);
    expect(await requests[1].clone().json()).toEqual({ nonce: "A".repeat(43) });
    expect(await requests[2].clone().json()).toEqual({
      grant: "signed-owner-proof",
    });
  });

  it("turns the screen's problems into errors with their code", async () => {
    const api = load();
    replies.push(
      new Response(
        JSON.stringify({
          status: 429,
          code: "locked",
          detail: "Too many wrong PINs; wait and try again.",
        }),
        {
          status: 429,
          headers: {
            "Content-Type": "application/problem+json",
            "Retry-After": "31",
          },
        },
      ),
    );
    const err = await api.openSetupSession("000000").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(api.LocalError);
    expect(err).toMatchObject({
      status: 429,
      code: "locked",
      retryAfter: "31",
      message: "Too many wrong PINs; wait and try again.",
    });
  });
});
