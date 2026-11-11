// SPDX-License-Identifier: Apache-2.0
import { inject, onBeforeUnmount, type InjectionKey } from "vue";
import { useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { isRefusal } from "@/api/http";
import { leaveFor, replaceWith } from "@/utils/leave";

// BECOMING is how a page takes the address of what it has kept, as the view that shows it provides it (PageView).
export const BECOMING: InjectionKey<(to: RouteLocationRaw) => Promise<void>> = Symbol("becoming");

// usePageRouter is the router for a page that goes somewhere once something has been answered: to the invoice it has
// sent, to the list once a draft is deleted, or to the not-found page, as nobody has what its address names. By then
// the person may have gone somewhere else, by a link or by the browser's Back, and that is where they stay: a page
// that has been left, which is one its address no longer names (PageView), moves nobody. Each way of moving says
// whether it did, for a page that has more to say to somebody who has gone.
export function usePageRouter() {
  const router = useRouter();
  const route = useRoute();
  const view = inject(BECOMING, null);

  let left = false;
  onBeforeUnmount(() => (left = true));
  async function still(move: () => unknown): Promise<boolean> {
    if (left) {
      return false;
    }
    await move();
    return true;
  }

  const push = (to: RouteLocationRaw): Promise<boolean> => still(() => router.push(to));
  const replace = (to: RouteLocationRaw): Promise<boolean> => still(() => router.replace(to));

  // become gives a page the address of what it has just kept in place of its own, as the editor of a new invoice takes
  // the draft's once it is saved. The page is still of the same thing, and stays as it is, where any other way to a new
  // address would make it anew.
  const become = (to: RouteLocationRaw): Promise<boolean> => still(() => (view ?? router.replace)(to));

  // notFound puts the not-found page in this one's place, at the address asked for. Admin's has a name of its own.
  const notFound = (): Promise<boolean> =>
    replace({
      name: router.hasRoute("admin-not-found") ? "admin-not-found" : "not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });

  // orNotFound is what a page reads of what its address names, or nothing once the not-found page has its place, as
  // nobody has that. Whatever else goes wrong is thrown, for the page to say.
  async function orNotFound<T>(read: Promise<T>): Promise<T | null> {
    try {
      return await read;
    } catch (e) {
      if (!isRefusal(e, "not_found")) {
        throw e;
      }
      await notFound();
      return null;
    }
  }

  return {
    ...router,
    push,
    replace,
    become,
    notFound,
    orNotFound,
    // The ways out of the app (utils/leave.ts), such as to PayPal's page.
    leaveFor: (address: string): Promise<boolean> => still(() => leaveFor(address)),
    replaceWith: (address: string): Promise<boolean> => still(() => replaceWith(address)),
  };
}
