// SPDX-License-Identifier: Apache-2.0
import type { RouteRecordRaw } from "vue-router";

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
