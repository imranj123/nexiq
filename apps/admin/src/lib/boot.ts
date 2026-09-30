// Takes the HTML boot splash (src/boot-splash.ts) away once the app has drawn
// a real page: not React's BootScreen, which looks the same and marks itself
// data-boot. It stays at least MIN_MS from navigation, so it's seen rather
// than flashed, then fades.
const MIN_MS = 600;
const FADE_MS = 300;

export function finishBoot(): void {
  const splash = document.getElementById("boot");
  const root = document.getElementById("root");
  if (!splash || !root) return;

  const ready = () => root.childElementCount > 0 && !root.querySelector("[data-boot]");
  const hide = () => {
    observer.disconnect();
    const wait = Math.max(0, MIN_MS - performance.now());
    window.setTimeout(() => {
      splash.classList.add("boot-done");
      window.setTimeout(() => splash.remove(), FADE_MS + 50);
    }, wait);
  };
  const observer = new MutationObserver(() => {
    if (ready()) hide();
  });
  observer.observe(root, { childList: true, subtree: true });
  if (ready()) hide();
}
