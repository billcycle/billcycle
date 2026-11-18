// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import type { Component } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

// onePage is the router of an app of one page, for the tests of a part drawn on its own that goes somewhere, or names
// its page, once the server has answered.
export const onePage = (component: Component = {}): Router =>
  createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component }] });

// onPage is what use makes as a page is set up, for the tests of a composable that belongs to the page using it: its
// notices are the page's, and it knows when the page has been left, which leave does.
export function onPage<T>(use: () => T): { made: T; leave: () => void } {
  let made!: T;
  const page = {
    setup() {
      made = use();
    },
    template: "<p>A page</p>",
  };
  const wrapper = mount(page, { global: { plugins: [onePage(page)] } });
  return { made, leave: () => wrapper.unmount() };
}
