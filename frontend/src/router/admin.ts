// SPDX-License-Identifier: Apache-2.0
import { createRouter, createWebHistory } from "vue-router";

import { adminGuard } from "@/router/adminGuards";
import { adminRoutes } from "@/router/adminRoutes";
import { focusTheContent, scrollBehavior } from "@/router/behaviour";

// adminBase is where admin's pages are, as the server wrote it into the page (admin.html) when it started. A page
// without the tag, as Vite's development server sends it, is admin under /admin/, where the source puts it.
export function adminBase(): string {
  return document.querySelector('meta[name="billcycle-admin-base"]')?.getAttribute("content") || "/admin/";
}

// Admin's router. Its routes are written within admin (/invoices), and it puts the base in front of every address it
// reads and writes, so a link to a page of admin is written the same wherever admin is served.
const router = createRouter({ history: createWebHistory(adminBase()), routes: adminRoutes, scrollBehavior });

router.beforeEach(adminGuard);
focusTheContent(router);

export default router;
