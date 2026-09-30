// The boot splash, written into each page's HTML at build time
// (vite.config.ts), so the first paint is the NEXIQ badge and a moving bar
// rather than a blank page. It sits over #root until the app has drawn a real
// page, then fades out (src/lib/boot.ts). React's BootScreen looks the same,
// so the hand-off can't be seen.
import type { HtmlTagDescriptor } from "vite";
import { markSvg } from "./components/nexiq-mark-paths";

// The theme's background, foreground, primary and muted (src/styles/globals.css),
// needed before the stylesheet arrives.
const css = `
html{background:oklch(0.985 0.002 75)}
html.dark{background:oklch(0.16 0.004 56)}
#boot{position:fixed;inset:0;z-index:2147483647;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:24px;
  background:oklch(0.985 0.002 75);color:oklch(0.2 0.006 56);transition:opacity .3s ease}
.dark #boot{background:oklch(0.16 0.004 56);color:oklch(0.965 0.005 78)}
#boot.boot-done{opacity:0;pointer-events:none}
#boot .boot-track{width:160px;height:4px;border-radius:9999px;overflow:hidden;background:oklch(0.955 0.005 75)}
.dark #boot .boot-track{background:oklch(0.26 0.006 56)}
#boot .boot-bar{width:40%;height:100%;border-radius:9999px;background:oklch(0.637 0.189 38.9);
  animation:boot-sweep 1.4s cubic-bezier(0.65,0,0.35,1) infinite}
.dark #boot .boot-bar{background:oklch(0.684 0.18 40.3)}
@keyframes boot-sweep{from{transform:translateX(-100%)}to{transform:translateX(250%)}}
@keyframes boot-pulse{50%{opacity:.4}}
@media (prefers-reduced-motion:reduce){#boot .boot-bar{width:100%;animation:boot-pulse 2s ease-in-out infinite}#boot{transition:none}}
`.trim();

export function bootSplashTags(): HtmlTagDescriptor[] {
  return [
    // The server swaps __CSP_NONCE__ for the response's nonce (cloud/internal/web).
    { tag: "style", attrs: { nonce: "__CSP_NONCE__" }, children: css, injectTo: "head" },
    { tag: "script", attrs: { src: "/theme.js" }, injectTo: "head" },
    {
      tag: "div",
      attrs: {
        id: "boot",
        role: "progressbar",
        "aria-busy": "true",
        "aria-label": "Loading NEXIQ",
      },
      children:
        markSvg("boot-mark", "currentColor", 64) +
        '<div class="boot-track"><div class="boot-bar"></div></div>',
      injectTo: "body-prepend",
    },
  ];
}
