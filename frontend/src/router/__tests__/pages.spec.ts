// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { h, type Component } from "vue";
import { createMemoryHistory, createRouter, type RouteRecordRaw } from "vue-router";

import SearchDialog from "@/features/search/SearchDialog.vue";
import { adminRoutes } from "@/router/adminRoutes";
import { routes } from "@/router/routes";

interface Page {
  name: string;
  load: () => Promise<{ default: unknown }>;
}

// Every page a router opens, and every frame round them, by its name, or its address where it has none, with what
// fetches its code when it is first visited.
function pages(all: readonly RouteRecordRaw[]): Page[] {
  return all.flatMap(({ name, path, component, children = [] }) => [
    ...(component ? [{ name: String(name ?? path), load: component as Page["load"] }] : []),
    ...pages(children),
  ]);
}

// A route names its page by the page's file, which is only asked for when somebody goes there: a page moved or misspelt
// would leave its address broken, with nothing to say so until then. Each is fetched here as a visit fetches it.
describe.each([
  ["the site", routes],
  ["admin", adminRoutes],
])("the routes of %s", (_, all) => {
  it.each(pages(all))("open a page there is at $name", { timeout: 30_000 }, async ({ load }) => {
    expect((await load()).default).toEqual(expect.objectContaining({ setup: expect.any(Function) }));
  });

  it("give no two pages the same name, which would leave one of them with no address", () => {
    const names = pages(all).map((page) => page.name);
    expect(names).toEqual([...new Set(names)]);
  });
});

// A page is made anew for each thing its address names (components/PageView.vue), but for these, which have their list
// or their tabs beside what is open, and read each one themselves as the address goes on to it.
it("the pages that stay as their address names another are the products, the reports and the payment events", () => {
  const staying = (all: readonly RouteRecordRaw[]): unknown[] =>
    all.flatMap(({ name, meta, children = [] }) => [...(meta?.stays ? [name] : []), ...staying(children)]);
  expect(staying([...routes, ...adminRoutes])).toEqual(["admin-product", "admin-reports", "admin-payment-events"]);
});

// The frame round admin's pages sits below the features, so its route hands it the search box, fetched as a page is.
it("admin's frame is handed the search box", async () => {
  const { search } = adminRoutes.find((route) => route.path === "/")!.props as { search: Component };
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: {} }] });
  const frame = mount(() => h(search, { open: false }), { global: { plugins: [router] } });
  await vi.waitFor(() => expect(frame.findComponent(SearchDialog).exists()).toBe(true));
  frame.unmount();
});
