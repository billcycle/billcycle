// SPDX-License-Identifier: Apache-2.0
import type { NavigationGuard, RouteLocationNormalized, RouteLocationRaw } from "vue-router";

import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";
import { safeNext } from "@/utils/links";

// portalGuard sends somebody not signed in to the portal from its pages to the sign-in page, which brings them back
// after, and somebody signed in who opens the sign-in page on to where it would send them; and a page their role at
// the customer does not open says so, at the address asked for. The server refuses the portal's calls on its own: this
// spares the person a page of refusals. The site's other pages (a document opened from
// its link, the system's own pages) need nobody signed in.
export const portalGuard: NavigationGuard = async (to) => {
  const signingIn = to.name === "portal-signin";
  if (!signingIn && !to.matched.some((record) => record.meta.customer)) {
    return true;
  }
  const session = usePortalSessionStore();
  let me: PortalSession | null;
  try {
    me = await session.whoami();
  } catch {
    // The server could not be asked. The page is shown, and says so when its own calls fail.
    return true;
  }
  if (signingIn) {
    return me ? safeNext(to.query.next) : true;
  }
  if (!me) {
    // The front page needs no ?next=: signing in goes there anyway.
    return { name: "portal-signin", query: to.fullPath === "/" ? {} : { next: to.fullPath } };
  }
  if (to.matched.some((record) => record.meta.can && !me.can.includes(record.meta.can))) {
    return noAccess(to);
  }
  return true;
};

// noAccess is the page saying the person's role does not open the page, at the address that was asked for.
function noAccess(to: RouteLocationNormalized): RouteLocationRaw {
  return {
    name: "portal-no-access",
    params: { pathMatch: to.path.slice(1).split("/") },
    query: to.query,
    hash: to.hash,
  };
}
