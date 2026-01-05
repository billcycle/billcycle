// SPDX-License-Identifier: Apache-2.0
import type { RouteRecordRaw } from "vue-router";

// Every page of admin, at its address within admin: the router puts admin's base in front (router/admin.ts), so a page
// here is /invoices, and a link to it is written that way. Each page is imported where its route is, as a function, so
// that its code is fetched when the page is first visited. What a route says of its page is declared with the site's
// routes (routes.ts).
export const adminRoutes: RouteRecordRaw[] = [
  // Admin's front page until staff can sign in, when it becomes the sign-in for anyone who has not and admin's home for
  // anyone who has. Until then it is the same placeholder as the site's.
  { path: "/", name: "admin-home", component: () => import("@/views/HomeView.vue") },
  // Every system page is drawn in the bare shell, so admin's is the site's own page, in admin's words.
  {
    path: "/:pathMatch(.*)*",
    name: "admin-not-found",
    component: () => import("@/views/NotFoundView.vue"),
    props: { admin: true },
    meta: { title: "notFound.title" },
  },
];
