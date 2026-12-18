import { configure } from "@testing-library/react";

// CI runs the tests next to the Go linter. A page that loads on demand can then
// need more than the default 1 second.
configure({ asyncUtilTimeout: 5000 });

// jsdom does not have these browser APIs, and Mantine uses them. A test file
// without jsdom has no window.
if (typeof window !== "undefined") {
  window.matchMedia = (query) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
  });
  // jsdom has no layout, so it cannot scroll.
  // New browsers return a promise, which must not become the cleanup of an effect.
  window.scrollTo = () => Promise.resolve() as unknown as undefined;
  window.HTMLElement.prototype.scrollIntoView = () => {};
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}
