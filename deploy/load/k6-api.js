// API load: what organization members' consoles and phones ask for, at a
// fixed arrival rate (an open model, so a slow server doesn't slow the
// test down and hide it). See deploy/load/README.md.
//
//   k6 run -e NEXIQ_API=https://api.nexiq-staging.app -e TOKEN=… -e RATE=500 \
//          -e DURATION=10m deploy/load/k6-api.js
//
// TOKEN is a bearer session in an organization with screens and content:
// a mobile session for the load organization (nexiqctl seed-review works).
import http from "k6/http";
import { check } from "k6";
import { Counter } from "k6/metrics";

const API = (__ENV.NEXIQ_API || "http://127.0.0.1:8787").replace(/\/$/, "");
const TOKEN = __ENV.TOKEN || "";
const RATE = parseInt(__ENV.RATE || "50", 10);
const DURATION = __ENV.DURATION || "2m";

if (!TOKEN) throw new Error("TOKEN is required: a bearer session in the organization to load");

export const options = {
  scenarios: {
    members: {
      executor: "constant-arrival-rate",
      rate: RATE,
      timeUnit: "1s",
      duration: DURATION,
      preAllocatedVUs: Math.max(10, RATE),
      maxVUs: Math.max(50, RATE * 4),
    },
  },
  thresholds: {
    http_req_failed: ["rate<0.001"],
    http_req_duration: ["p(95)<300", "p(99)<1000"],
    // Requests k6 couldn't start on time: the load generator is too small.
    dropped_iterations: ["count<=" + Math.ceil(RATE * 0.01)],
    checks: ["rate>0.999"],
  },
  summaryTrendStats: ["min", "med", "p(95)", "p(99)", "max"],
};

const writes = new Counter("nexiq_writes");

const headers = { Authorization: `Bearer ${TOKEN}`, "User-Agent": "nexiq-k6-api" };

// Weighted as the consoles and the app ask: the fleet most, content next.
const READS = [
  { w: 30, path: "/v1/devices" },
  { w: 20, path: "/v1/me" },
  { w: 15, path: "/v1/playlists" },
  { w: 15, path: "/v1/media" },
  { w: 15, path: "/v1/reports/uptime" },
];
const TOTAL = READS.reduce((n, r) => n + r.w, 0);

function pick() {
  let x = Math.random() * TOTAL;
  for (const r of READS) {
    x -= r.w;
    if (x < 0) return r;
  }
  return READS[0];
}

export default function () {
  // One request in twenty is a write: renaming yourself is harmless and
  // exercises the write path, validation and the audit log.
  if (Math.random() < 0.05) {
    const res = http.patch(`${API}/v1/account`, JSON.stringify({ name: `Load ${__VU}` }), {
      headers: { ...headers, "Content-Type": "application/json", "X-Requested-With": "k6" },
      tags: { route: "PATCH /v1/account" },
    });
    writes.add(1);
    check(res, { "write ok": (r) => r.status === 200 || r.status === 204 });
    return;
  }
  const r = pick();
  const res = http.get(API + r.path, { headers, tags: { route: `GET ${r.path}` } });
  check(res, { "read ok": (x) => x.status === 200 });
}
