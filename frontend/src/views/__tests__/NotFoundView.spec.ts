// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { beforeEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import NotFoundView from "@/views/NotFoundView.vue";

const Blank = { template: "<p>page</p>" };
let router: Router;
beforeEach(() => {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-home", component: Blank },
      { path: "/sign-in", name: "portal-signin", component: Blank },
      { path: "/home", name: "admin-home", component: Blank },
    ],
  });
});

const ways = (w: VueWrapper) => w.findAll("a.btn").map((a) => [a.text(), a.attributes("href")]);

describe("the page at an address that leads nowhere", () => {
  it("says on the site how an emailed document opens, and leads to the account and to signing in", () => {
    const w = mount(NotFoundView, { global: { plugins: [router] } });
    expect(w.get("h1").text()).toBe("Page not found");
    expect(w.get("main p").text()).toBe(
      "The address may be mistyped, or the page may have moved. An invoice or quote from an email opens from the link " +
        "in that email.",
    );
    expect(ways(w)).toEqual([
      ["Go to your account", "/"],
      ["Sign in", "/sign-in"],
    ]);
  });

  it("says nothing of emailed links in admin, and leads to admin's home", () => {
    const w = mount(NotFoundView, { props: { admin: true }, global: { plugins: [router] } });
    expect(w.get("main p").text()).toBe("The address may be mistyped, or the page may have moved.");
    expect(ways(w)).toEqual([["Go to the home page", "/home"]]);
  });
});
