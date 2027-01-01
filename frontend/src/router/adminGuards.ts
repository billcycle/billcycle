// SPDX-License-Identifier: Apache-2.0
import type { NavigationGuard, RouteLocationNormalized, RouteLocationRaw } from "vue-router";

import { stepFor, useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { safeNext } from "@/utils/links";

// adminGuard sends each page of admin to the one the person can see. A BillCycle with no account yet has only setup to
// offer, which says how to open it again once its thirty minutes are up; once there is an account, setup leads where
// signing in does. Somebody not signed in goes to the sign-in page, which brings them back after. A session with a step
// of signing in still to take goes to that step, and nowhere else (stepFor): the code two-step sign-in asks for, which
// the sign-in page takes and then brings them back; a password of their own in place of a temporary one; and setting
// two-step sign-in up. Somebody signed in who opens the sign-in page, or a step they have taken, goes on; and a page the
// person's role does not allow says so, at the address asked for, as the server would refuse everything on it. The
// server refuses all of these on its own: this spares the person a page of refusals.
export const adminGuard: NavigationGuard = async (to) => {
  const signingIn = to.name === "admin-sign-in";
  const choosing = to.name === "admin-password";
  const twoStep = to.name === "admin-two-step";
  const settingUp = to.name === "admin-setup";
  if (!signingIn && !choosing && !twoStep && !settingUp && !to.matched.some((record) => record.meta.signedIn)) {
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
  const step = me ? stepFor(me) : null;
  if (signingIn) {
    if (!me || step === "admin-sign-in") {
      return true;
    }
    return step ? { name: step } : safeNext(to.query.next);
  }
  if (!me || step === "admin-sign-in") {
    return { name: "admin-sign-in", query: choosing || twoStep ? {} : { next: to.fullPath } };
  }
  if (step) {
    return to.name === step ? true : { name: step };
  }
  if (choosing || twoStep) {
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
