// SPDX-License-Identifier: Apache-2.0
import { config } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach } from "vitest";

import { i18n } from "@/i18n";

// Every component a test mounts has the translator, as every page of the application does. Without it, a component's
// useI18n() throws before the component draws anything.
config.global.plugins = [i18n];

// Every test has stores of its own, as every visit to the page does: a store is made when it is first used, in the
// Pinia that is active, and a new Pinia has none of what an earlier test left in the old one.
beforeEach(() => {
  setActivePinia(createPinia());
});

// jsdom is a page without a screen: it cannot say whether the system prefers a dark colour scheme, which the colour
// mode asks, so here the system prefers a light one and says nothing when that changes. A test about the system
// changing says otherwise for itself.
if (typeof window.matchMedia !== "function") {
  window.matchMedia = (query: string): MediaQueryList =>
    ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    }) as MediaQueryList;
}

// jsdom draws nothing, so nothing in it has a size, and it has no ResizeObserver to say when a size changes. Here one
// watches and never calls; a test about a size gives one for itself (StepsChart.spec.ts).
if (typeof window.ResizeObserver !== "function") {
  window.ResizeObserver = class {
    observe(): void {}
    unobserve(): void {}
    disconnect(): void {}
  };
}
