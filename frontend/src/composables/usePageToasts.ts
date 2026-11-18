// SPDX-License-Identifier: Apache-2.0
import {
  getCurrentInstance,
  inject,
  onBeforeUnmount,
  toValue,
  type ComponentInternalInstance,
  type MaybeRefOrGetter,
} from "vue";
import { routeLocationKey } from "vue-router";

import { t } from "@/i18n";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

// What each page on show has said it is of, for the notices of its parts to name too.
const names = new WeakMap<ComponentInternalInstance, MaybeRefOrGetter<string | undefined>>();

// usePageToasts is the short notices of a page, and of the parts of one: what was done, or what went wrong. What a page
// asks for is done, or refused, whether or not the person waits for the answer, and they are told of it wherever they
// have gone on to by then. There, "Draft saved." is said of nothing they can see. So a notice of a page that has been
// left leads with what that page was of, unless its own words name it.
//
// of is what the page is of, as a page whose address names something says once it has read it: an invoice's number, a
// customer's name. The parts of the page need not say it again, though a part whose notices are of something else, such
// as the invoice autopay tried, says so. A page that says nothing is of what its route says of it, such as Settings ›
// Payments. In the portal, once somebody who signs in for several customers has opened another, a notice leads with the
// customer it is of, as all they see is the other's.
export function usePageToasts(of?: MaybeRefOrGetter<string | undefined>) {
  const toasts = useToastsStore();
  const part = getCurrentInstance()!;
  const title = inject(routeLocationKey, null)?.meta.title;
  const portal = usePortalSessionStore();
  const customer = portal.me?.customer;
  // A page says what it is of before anything it uses says what its own notices are of.
  if (of !== undefined && !names.has(part)) {
    names.set(part, of);
  }
  let left = false;
  onBeforeUnmount(() => (left = true));

  function named(): string {
    if (customer && portal.me && portal.me.customer.slug !== customer.slug) {
      return customer.name;
    }
    let name = toValue(of);
    for (let at: ComponentInternalInstance | null = part; at && !name; at = at.parent) {
      name = toValue(names.get(at));
    }
    return name || (title ? t(title) : "");
  }

  // said is a notice as it is to be said: its message, and what more there is to say after it.
  function said(message: string, detail?: string): [string, string | undefined] {
    const words = detail ? `${message} ${detail}` : message;
    return !left || words.includes(named()) ? [message, detail] : [named(), words];
  }

  return {
    success: (message: string, detail?: string, icon?: string): void => toasts.success(...said(message, detail), icon),
    error: (message: string, detail?: string): void => toasts.error(...said(message, detail)),
    // gone says whether the page, or the part of it that asks, has been left.
    gone: (): boolean => left,
  };
}
