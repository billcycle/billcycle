// SPDX-License-Identifier: Apache-2.0
// What a route says of its page, on either page's router. The compiler applies this declaration to every file once
// this file is in the program. That means the parts that read a page's meta (the tab's title, admin's bar) never import
// it, which suits them: they sit below the router and must not import it. tsconfig.app.json reaches this file through
// its glob over src/. tsconfig.vitest.json names it, because a test program holds only the files its tests import.
import type { Permission } from "@/stores/adminSession";
import type { Capability } from "@/stores/portalSession";

declare module "vue-router" {
  interface RouteMeta {
    // The key of the words that say what the page is, for the title of the tab ("Page not found · BillCycle"). A page
    // that has to read something to say it, such as which invoice, says it itself (usePageTitle), and this is what the
    // tab says until it does.
    title?: string;
    // A page that has its list, or its tabs, beside what is open stays as it is while its address goes from one to the
    // next. Any other is made anew for each thing its address names (components/PageView.vue).
    stays?: boolean;

    // The site's alone: the page needs a customer's contact signed in to the portal (router/portalGuards.ts).
    customer?: boolean;
    // The site's alone: the page needs a role at the customer that allows this (services/portal/roles.go), or it says
    // No access at the address asked for.
    can?: Capability;

    // Admin's alone, from here down.
    // The page needs somebody signed in to admin; the pages within it inherit it.
    signedIn?: boolean;
    // The page needs a role that allows this (router/adminGuards.ts).
    permission?: Permission;
    // The places above the page in admin's bar ("Settings › Team"), each the key of its words and the route it leads to.
    // The page's own title ends them.
    crumbs?: { title: string; name: string }[];
  }
}
