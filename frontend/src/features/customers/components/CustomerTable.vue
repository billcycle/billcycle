<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed, ListedSubscription, Owed } from "@/features/customers/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { calendarDay, shortDay } from "@/utils/dates";
import { money } from "@/utils/money";

// A list of customers: each one's tile and name, with who to deal with there and where they are under it; their
// subscription, as the drawing's: what each invoice bills before tax and how often ("$950.00 a month"), over its name,
// or over how it stands when that is not billing as usual ("Cancelled, ends Dec 31", "Starts Jan 1, 2027", "Paused
// until Jan 1, 2027", "Ended Jul 31"), with how many others they have, or None, muted; their autopay, chipped with the
// card or bank account it charges, in red while it retries an invoice of theirs, with how many times the bank declined
// it and the day of the next try under it, else, under a card that runs out this month or next, a warning; Paused while
// it waits for another method, or Off, muted; how far their contact has come into the portal, as the drawing marks it:
// a green dot and when they last visited, Invited with the day under it, or Never signed in, muted; and their balance,
// with what of it is overdue in red under it, or nothing owed, muted, in their currency, and the account credit they
// have in green under that. As drawn, the subscription folds away below large screens, autopay below medium ones and
// the portal below the widest, and the balance stays beside the name on a phone. Each row opens the customer's page;
// its name is the link to it, for the keyboard. A list with none in it says why (empty).
//
// foot, on the Owing tab, is the drawing's total row: how many customers the list holds, every page of it, and what
// they owe, in each currency.
withDefaults(defineProps<{ customers: Listed[]; empty: string; foot?: { count: number; owed: Owed[] } | null }>(), {
  foot: null,
});
const { t, locale } = useI18n();
const { place } = useCustomerWords();
const subWords = useSubscriptionWords();
const autopay = useAutopayWords();
const tries = useTriesWords();
const router = useRouter();

const opening = (c: Listed): RouteLocationRaw => ({ name: "admin-customer", params: { slug: c.slug } });
const under = (c: Listed): string => [c.contact, place(c)].filter(Boolean).join(" · ");
const amount = (o: Owed): string => money(o.total, o.currency, locale.value);
const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);

// state is the line under a subscription's amount: how it stands when that is not billing as usual, else its name;
// then how many others the customer has that have not ended.
function state(s: ListedSubscription): string {
  let said = s.name;
  if (s.cancelled && standing(s) === "cancelled") {
    said = t("customers.subCancelled", { day: calendarDay(s.cancelled.ends_on) });
  } else if (s.status === "scheduled") {
    said = t("customers.subStarts", { day: calendarDay(s.starts_on) });
  } else if (s.status === "paused") {
    said = s.paused_until
      ? t("customers.subPausedUntil", { day: calendarDay(s.paused_until) })
      : t("customers.subPaused");
  } else if (s.status === "ended") {
    said = s.ended_on ? t("customers.subEnded", { day: calendarDay(s.ended_on) }) : t("customers.subEndedNoDay");
  }
  return s.more > 0 ? t("customers.subMore", { what: said, n: count(s.more) }) : said;
}

// expires is the warning under a card autopay charges that runs out this month or next, or "".
function expires(c: Listed): string {
  const left = c.autopay.method?.expires_in;
  return left === 0 ? t("customers.expiresThisMonth") : left === 1 ? t("customers.expiresNextMonth") : "";
}

// failing is the line under the card or bank account while autopay retries an invoice of the customer's, as the
// drawing's: how many times the bank declined it and the day of the next try, how many alone once none is left; or "".
function failing(c: Listed): string {
  const f = c.autopay.failing;
  if (!f) {
    return "";
  }
  const times = tries.times(f.tries);
  return f.next
    ? t("customers.autopayFailing", { times, day: calendarDay(f.next) })
    : t("customers.autopayFailingLast", { times });
}

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(c: Listed, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(c));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("customers.customer") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("customers.subscriptionColumn") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("customers.autopayColumn") }}</th>
          <th scope="col" class="d-none d-xl-table-cell">{{ t("customers.portal.column") }}</th>
          <th scope="col" class="bc-money">{{ t("customers.balance") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in customers" :key="c.slug" @click="open(c, $event)">
          <td>
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="c.name" />
              <span class="min-w-0">
                <RouterLink :to="opening(c)" class="fw-semibold text-reset text-decoration-none">{{
                  c.name
                }}</RouterLink>
                <span v-if="under(c)" class="bc-cell-sub">{{ under(c) }}</span>
              </span>
            </span>
          </td>
          <td class="d-none d-lg-table-cell" data-test="subscription">
            <template v-if="c.subscription">
              <span class="bc-num">{{ subWords.amount(c.subscription.amount, c.subscription.currency) }}</span>
              {{ " " }}<span class="text-body-secondary">{{ subWords.per(c.subscription) }}</span>
              <span class="bc-cell-sub">{{ state(c.subscription) }}</span>
            </template>
            <span v-else class="text-body-secondary">{{ t("customers.noSubscription") }}</span>
          </td>
          <td class="d-none d-md-table-cell" data-test="autopay">
            <template v-if="c.autopay.method">
              <BaseChip
                :tone="c.autopay.failing ? 'danger' : 'success'"
                :icon="c.autopay.method.method === 'bank_account' ? 'bank' : 'credit-card'"
                >{{ autopay.method(c.autopay.method) }}</BaseChip
              >
              <span v-if="failing(c)" class="bc-cell-sub text-danger">{{ failing(c) }}</span>
              <span v-else-if="expires(c)" class="bc-cell-sub text-warning-emphasis">{{ expires(c) }}</span>
            </template>
            <BaseChip v-else-if="c.autopay.status !== 'off'" tone="warning" icon="pause-circle">{{
              t("customers.autopayPaused")
            }}</BaseChip>
            <span v-else class="text-body-secondary">{{ t("customers.autopayNone") }}</span>
          </td>
          <td class="d-none d-xl-table-cell">
            <span
              v-if="c.portal.standing === 'visited' && c.portal.at"
              class="d-inline-flex align-items-center gap-2 text-nowrap"
            >
              <span class="bc-dot ok" aria-hidden="true"></span
              >{{ t("customers.portal.listVisited", { day: shortDay(c.portal.at) }) }}
            </span>
            <template v-else-if="c.portal.standing === 'invited' && c.portal.at">
              <StatusBadge tone="accent">{{ t("customers.portal.listInvited") }}</StatusBadge>
              <span class="bc-cell-sub">{{ shortDay(c.portal.at) }}</span>
            </template>
            <span v-else class="text-body-secondary">{{ t("customers.portal.never") }}</span>
          </td>
          <td class="bc-money">
            <template v-if="c.owed.length > 0">
              <span v-for="o in c.owed" :key="o.currency" class="d-block">{{ amount(o) }}</span>
            </template>
            <span v-else class="text-body-secondary">{{ amount({ currency: c.currency, total: 0 }) }}</span>
            <span v-for="o in c.overdue" :key="`overdue-${o.currency}`" class="bc-cell-sub text-danger">{{
              t("customers.overdueLine", { amount: amount(o) })
            }}</span>
            <span v-if="c.credit > 0" class="bc-cell-sub text-success">{{
              t("customers.creditLine", { amount: amount({ currency: c.currency, total: c.credit }) })
            }}</span>
          </td>
        </tr>
        <tr v-if="customers.length === 0">
          <td colspan="5" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
      <tfoot v-if="foot && customers.length > 0" class="bc-admin-foot">
        <tr>
          <td>
            <span class="fw-semibold">{{ t("customers.footOwe", { n: count(foot.count) }, foot.count) }}</span>
          </td>
          <td class="d-none d-lg-table-cell"></td>
          <td class="d-none d-md-table-cell"></td>
          <td class="d-none d-xl-table-cell"></td>
          <td class="bc-money">
            <span v-for="o in foot.owed" :key="o.currency" class="d-block fw-bold">{{ amount(o) }}</span>
          </td>
        </tr>
      </tfoot>
    </table>
  </div>
</template>
