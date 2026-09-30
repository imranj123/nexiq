// Sets the theme before the first paint, so a light-theme page never flashes
// dark. A file, not inline: the pages' CSP allows no inline scripts. Keep in
// step with src/lib/theme.tsx (key, values, dark by default).
(function () {
  var theme = "dark";
  try {
    var v = localStorage.getItem("nexiq-theme");
    if (v === "light" || v === "dark" || v === "system") theme = v;
  } catch (e) {
    // Storage can be unavailable (private windows); the default applies.
  }
  if (theme === "system") {
    theme =
      window.matchMedia && matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  document.documentElement.classList.toggle("dark", theme === "dark");
})();
