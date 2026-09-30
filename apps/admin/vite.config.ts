import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";
import { bootSplashTags } from "./src/boot-splash";

// Three consoles, three bundles: the platform console (admin.<domain>), an
// organization's console (<slug>.<domain>) and the public app (app.<domain>).
// Tenants never download platform code. In production the cloud serves the
// right page for each host; in development, hostEntry does the same.
const entries = {
  platform: "platform.html",
  org: "org.html",
  public: "public.html",
} as const;

// In development the page calls the API on its own host, as in production:
// Vite forwards /v1 and /config.js to the cloud and keeps the Host header,
// which is what tells the cloud whether this is app., admin. or an
// organization. Open http://app.nexiq.localhost:5173.
const cloud = process.env.NEXIQ_CLOUD_URL ?? "http://localhost:8787";
const baseDomain = process.env.NEXIQ_BASE_DOMAIN ?? "nexiq.localhost";

export function entryFor(host: string, base = baseDomain): keyof typeof entries {
  const name = host.replace(/:\d+$/, "").toLowerCase();
  if (name === `admin.${base}`) return "platform";
  if (name === `app.${base}` || name === base || !name.endsWith(`.${base}`)) return "public";
  return "org";
}

function hostEntry(): Plugin {
  return {
    name: "nexiq-host-entry",
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        const url = req.url ?? "/";
        const wantsPage =
          req.method === "GET" &&
          (req.headers.accept ?? "").includes("text/html") &&
          !/^\/(v1|@|src|node_modules|config\.js)/.test(url) &&
          !/\.[a-z0-9]+(\?|$)/i.test(url.split("?")[0]);
        if (wantsPage) req.url = "/" + entries[entryFor(req.headers.host ?? "")];
        next();
      });
    },
  };
}

/** Writes the boot splash into every page (src/boot-splash.ts). */
function bootSplash(): Plugin {
  return { name: "nexiq-boot-splash", transformIndexHtml: () => bootSplashTags() };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), hostEntry(), bootSplash()],
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  build: {
    manifest: true,
    rollupOptions: {
      input: entries,
      output: {
        // Libraries by what uses them, so a page loads only what it needs and
        // a release that changes app code leaves vendor chunks cached.
        manualChunks(id) {
          // Match the package directory itself: /react-dom/ must not catch
          // @floating-ui/react-dom, or vendor-react and vendor-ui import
          // each other and React is undefined when the UI chunk runs.
          const pkg = /[\\/]node_modules[\\/]((?:@[^\\/]+[\\/])?[^\\/]+)[\\/]/.exec(id)?.[1];
          if (!pkg) return undefined;
          if (/^(recharts|d3-.+|victory-vendor)$/.test(pkg)) return "vendor-charts";
          if (pkg.startsWith("@dnd-kit/")) return "vendor-dnd";
          if (pkg === "qrcode") return "vendor-qr";
          if (/^(react|react-dom|scheduler|react-router|react-router-dom)$/.test(pkg))
            return "vendor-react";
          if (/^(@radix-ui\/.+|radix-ui|cmdk|@floating-ui\/.+)$/.test(pkg)) return "vendor-ui";
          return "vendor";
        },
      },
    },
  },
  server: {
    port: 5173,
    allowedHosts: [`.${baseDomain}`],
    proxy: {
      "/v1": { target: cloud, changeOrigin: false },
      "/config.js": { target: cloud, changeOrigin: false },
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    restoreMocks: true,
    // The API client's base; the tests' MSW server answers here.
    env: { VITE_API_URL: "http://api.test" },
  },
});
