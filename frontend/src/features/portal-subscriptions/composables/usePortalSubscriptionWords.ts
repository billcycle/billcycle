// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { PortalSubscription } from "@/features/portal-subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore } from "@/stores/business";
import { longDay } from "@/utils/dates";
import { money } from "@/utils/money";

// usePortalSubscriptionWords says a subscription as both of the portal's pages do. Under its name is what it bills
// before tax and how often, with when it started, as the drawing has it ("$950.00 every month, on the 1st · since
// March 1, 2024"): one yet to start says when it starts, and one that has ended when it started. One set to end says
// that day too, and so does one the customer cancelled, the day it runs to. Its next invoice is its first until it
// starts, as the drawing calls a new customer's.
export function usePortalSubscriptionWords() {
  const { t, locale } = useI18n();
  const words = useSubscriptionWords();
  const business = useBusinessStore();

  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  function line(sub: PortalSubscription): string {
    const day = longDay(sub.starts_on);
    const parts = [
      t("portalSubscriptions.amountEvery", { amount: amount(sub.amount, sub.currency), every: words.everyAfter(sub) }),
      sub.status === "scheduled"
        ? t("portalSubscriptions.starts", { day })
        : sub.status === "ended"
          ? t("portalSubscriptions.started", { day })
          : t("portalSubscriptions.since", { day }),
    ];
    const ends = sub.status === "ended" ? null : (sub.cancelled?.ends_on ?? sub.ends_on);
    if (ends) {
      parts.push(t("portalSubscriptions.ends", { day: longDay(ends) }));
    }
    return parts.join(" · ");
  }

  const nextTitle = (sub: PortalSubscription): string =>
    sub.status === "scheduled" ? t("portalSubscriptions.firstInvoice") : t("portalSubscriptions.nextInvoice");

  // sub is the line under the page's title: what the business bills them for every month, as the drawing says it, or
  // on a schedule while any of theirs runs otherwise; by the business's name once it has one.
  function sub(subs: PortalSubscription[]): string {
    const monthly = subs.every((s) => s.every_unit === "months" && s.every_count === 1);
    const name = business.facts?.name ?? "";
    if (monthly) {
      return name ? t("portalSubscriptions.sub", { business: name }) : t("portalSubscriptions.subNoName");
    }
    return name ? t("portalSubscriptions.subSchedule", { business: name }) : t("portalSubscriptions.subScheduleNoName");
  }

  return { amount, line, nextTitle, sub, status: words.status, tone: words.tone, everyAfter: words.everyAfter };
}
