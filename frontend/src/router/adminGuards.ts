// SPDX-License-Identifier: Apache-2.0
import type { NavigationGuard, RouteLocationNormalized, RouteLocationRaw } from "vue-router";

import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { safeNext } from "@/utils/links";

// adminGuard sends each page of admin to the one the person can see. A BillCycle with no account yet has only setup to
// offer, which says how to open it again once its thirty minutes are up; once there is an account, setup leads where
// signing in does. Somebody not signed in goes to the sign-in page, which brings them back after; a session opened
// with a temporary password goes to choosing a password, and nowhere else; somebody signed in who opens the sign-in
// page goes on; and a page the person's role does not allow says so, at the address asked for, as the server would
// refuse everything on it. The server refuses all of these on its own: this spares the person a page of refusals.
export const adminGuard: NavigationGuard = async (to) => {
  const signingIn = to.name === "admin-sign-in";
  const choosing = to.name === "admin-password";
  const settingUp = to.name === "admin-setup";
  if (!signingIn && !choosing && !settingUp && !to.matched.some((record) => record.meta.signedIn)) {
    return true;
  }
  const session = useAdminSessionStore();
  let me: Staff | null;
  let empty: boolean;
  try {
    [empty, me] = await Promise.all([session.needsSetup(), session.whoami()]);
  } catch {
    // The server could not be asked. The page is shown, and says so when its own calls fail.
    return true;
  }
  if (empty) {
    return settingUp ? true : { name: "admin-setup" };
  }
  if (settingUp) {
    return me ? { name: "admin-home" } : { name: "admin-sign-in" };
  }
  if (signingIn) {
    if (!me) {
      return true;
    }
    return me.must_choose_password ? { name: "admin-password" } : safeNext(to.query.next);
  }
  if (!me) {
    return { name: "admin-sign-in", query: choosing ? {} : { next: to.fullPath } };
  }
  if (me.must_choose_password) {
    return choosing ? true : { name: "admin-password" };
  }
  if (choosing) {
    return { name: "admin-home" };
  }
  if (to.matched.some((record) => record.meta.permission && !session.can(record.meta.permission))) {
    return noAccess(to);
  }
  return true;
};

// noAccess is the page saying the person's role does not open the page, at the address that was asked for.
function noAccess(to: RouteLocationNormalized): RouteLocationRaw {
  return {
    name: "admin-no-access",
    params: { pathMatch: to.path.slice(1).split("/") },
    query: to.query,
    hash: to.hash,
  };
}
