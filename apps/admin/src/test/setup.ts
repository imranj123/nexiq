import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach } from "vitest";
import { server } from "./server";

// Anything a test doesn't answer is a bug in the test. The server listens
// before the test file loads: openapi-fetch keeps the fetch it finds at import.
server.listen({ onUnhandledRequest: "error" });
afterEach(() => {
  server.resetHandlers();
  // Without vitest globals, Testing Library can't register its own cleanup.
  cleanup();
  try {
    localStorage.clear();
  } catch {
    // Some tests replace storage.
  }
});
afterAll(() => server.close());

// jsdom lacks these; Radix and the sidebar ask for them.
if (!window.matchMedia) {
  window.matchMedia = (query: string) =>
    ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }) as MediaQueryList;
}
if (!("ResizeObserver" in window)) {
  class RO {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  (window as unknown as { ResizeObserver: typeof RO }).ResizeObserver = RO;
}
Element.prototype.scrollIntoView ??= () => {};
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.releasePointerCapture ??= () => {};
