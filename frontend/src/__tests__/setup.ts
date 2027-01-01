// SPDX-License-Identifier: Apache-2.0
import { config } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterAll, beforeEach, vi } from "vitest";

import { i18n } from "@/i18n";
import "@/i18n/admin";
import { setBusinessZone, setChosenZone } from "@/utils/dates";

// Every component a test mounts has the translator, as every page of the application does. Without it, a component's
// useI18n() throws before the component draws anything.
config.global.plugins = [i18n];

// The day it is for the tests, whatever day they are run on: one of the year that what they show is of. A page writes
// a day of any other year with its year, so that a test which reads "Jan 1" on one day would have to read "Jan 1,
// 2027" on the next. A test about time says what time it is for itself, and has the day back once it is done.
const TODAY = new Date(2026, 11, 8, 12, 0);
vi.setSystemTime(TODAY);

// Every test has stores of its own, as every visit to the page does: a store is made when it is first used, in the
// Pinia that is active, and a new Pinia has none of what an earlier test left in the old one. Nor has it been told the
// business's time zone, or one that somebody chose for themselves: until a test says one, times are in the zone that
// vitest.config.ts gives the tests, so that a test that makes a time from the clock reads it as it made it.
beforeEach(() => {
  if (vi.getMockedSystemTime() === null) {
    vi.setSystemTime(TODAY);
  }
  setActivePinia(createPinia());
  setBusinessZone("");
  setChosenZone("");
});

// Bootstrap ends a window's or a toast's transition with a timer of its own, a few milliseconds after it starts, as
// jsdom has no transitions to wait for, and its end may start another. A test file that ends with one waiting leaves
// it to go off in the next file's page, whose Event is another page's, and jsdom refuses it: an error no test made,
// which fails the run once the machine is busy enough to delay it. So each file waits for them before it ends, a few
// times over for those that start another: a timer goes off after every one set to go off before it.
afterAll(async () => {
  for (let i = 0; i < 5; i++) {
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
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
