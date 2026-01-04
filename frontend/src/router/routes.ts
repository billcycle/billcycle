// SPDX-License-Identifier: Apache-2.0
import type { RouteRecordRaw } from "vue-router";

// What a route says of its page.
declare module "vue-router" {
  interface RouteMeta {
    // The key of the words that say what the page is, for the title of the tab ("Page not found · BillCycle"). A page
    // that has to read something to say it, such as which invoice, says it itself (usePageTitle), and this is what the
    // tab says until it does.
    title?: string;
  }
}

// Every page, at the addresses the Go server sends the interface for: every path that is not the API's or the
// server's own. Each page is imported where its route is, as a function, so that its code is fetched when the page is
// first visited and not with the rest.
export const routes: RouteRecordRaw[] = [
  { path: "/", name: "home", component: () => import("@/views/HomeView.vue") },
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { title: "notFound.title" },
  },
];
