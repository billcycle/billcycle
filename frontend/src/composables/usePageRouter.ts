// SPDX-License-Identifier: Apache-2.0
import { inject, type InjectionKey } from "vue";
import { useRouter, type RouteLocationRaw } from "vue-router";

// BECOMING is how a page takes the address of what it has kept, as the view that shows it provides it (PageView).
export const BECOMING: InjectionKey<(to: RouteLocationRaw) => Promise<void>> = Symbol("becoming");

// usePageRouter is what a page does with its address beyond a link.
export function usePageRouter() {
  const router = useRouter();
  const view = inject(BECOMING, null);

  // become gives a page the address of what it has just kept in place of its own, as the editor of a new invoice takes
  // the draft's once it is saved. The page is still of the same thing, and stays as it is, where any other way to a new
  // address would make it anew.
  async function become(to: RouteLocationRaw): Promise<void> {
    await (view ?? router.replace)(to);
  }

  return { become };
}
