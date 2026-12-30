// Polyfill Web Animations API hooks used by Svelte 5's `animate:flip` in jsdom.
if (typeof Element !== "undefined") {
  if (!Element.prototype.getAnimations) {
    Element.prototype.getAnimations = () => [];
  }
  if (!Element.prototype.animate) {
    Element.prototype.animate = (() => ({
      cancel: () => {},
      finish: () => {},
      play: () => {},
      pause: () => {},
      reverse: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      onfinish: null,
      oncancel: null,
      finished: Promise.resolve(),
    })) as unknown as typeof Element.prototype.animate;
  }
}

// Polyfill CSS.escape for jsdom tests that mount components using querySelector escapes.
if (typeof globalThis.CSS === "undefined") {
  globalThis.CSS = {
    escape: (value: string) => value.replace(/([^\w-])/g, "\\$1"),
  } as typeof CSS;
} else if (typeof globalThis.CSS.escape !== "function") {
  globalThis.CSS.escape = (value: string) => value.replace(/([^\w-])/g, "\\$1");
}
