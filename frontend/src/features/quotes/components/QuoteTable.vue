<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed } from "@/features/quotes/api";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, daysApart, fromToday, localDay } from "@/utils/dates";

// A list of quotes, as the drawing's: each one's number, with what it is for under it; who it is for; the days it was
// sent and is valid until; what it comes to once, with tax, and what it bills every month, before tax; and where it
// stands. On a phone the list keeps the quote, its one-time total and its status, and the line under the number names
// the customer instead, as drawn; there the table's inner cells give up some of their padding to fit (bc-admin-tight).
// A customer's own list (withCustomer false) has no customer column, its second line is always what the quote is for,
// and it folds its days and monthly amount away below a tablet, as the drawing's customer page has it.
//
// A draft has not been sent, so its day sent is a dash, as is the monthly amount of a quote that bills nothing monthly.
// One waiting on its customer says under its last day how soon it runs out: in days, in the warning colour, in its last
// three weeks, and otherwise as a calendar would; and under its status whether the customer has viewed it since it was
// last sent, which a phone says after the customer instead. Each is badged with where it stands, in the brand kit's
// colour for pending, approved and declined, and the muted frame for a draft and one run out.
//
// A draft's row opens it in the editor, for a role that may write quotes, and a quote sent opens its own page; the
// number is the link to it, for the keyboard.
const props = withDefaults(defineProps<{ quotes: Listed[]; empty: string; withCustomer?: boolean; today?: string }>(), {
  withCustomer: true,
  today: "",
});
const { t, locale } = useI18n();
const words = useQuoteWords();
const router = useRouter();
const session = useAdminSessionStore();

function opening(q: Listed): RouteLocationRaw | null {
  if (q.status !== "draft") {
    return { name: "admin-quote", params: { number: q.number } };
  }
  return session.can("documents.write") ? { name: "admin-quote-edit", params: { number: q.number } } : null;
}
// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(q: Listed, event: MouseEvent): void {
  const to = opening(q);
  if (to && !(event.target as Element).closest("a, button, input")) {
    void router.push(to);
  }
}

// The days a quote waiting on its customer has left, counted from the business's today, which the list is sent with;
// null for any other, or without today.
const left = (q: Listed): number | null =>
  q.status === "pending" && props.today ? daysApart(props.today, q.valid_until) : null;
const soon = (n: number): string => new Intl.RelativeTimeFormat(locale.value, { numeric: "auto" }).format(n, "day");
// The day the customer viewed one, where the browser is: "Dec 1".
const viewedOn = (q: Listed): string => (q.viewed_at ? calendarDay(localDay(q.viewed_at)) : "");
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-admin-tight bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("quotes.quote") }}</th>
          <th v-if="withCustomer" scope="col" class="d-none d-md-table-cell">{{ t("quotes.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("quotes.sent") }}</th>
          <th scope="col" class="d-none" :class="withCustomer ? 'd-lg-table-cell' : 'd-md-table-cell'">
            {{ t("quotes.validUntil") }}
          </th>
          <th scope="col" class="bc-money">{{ t("quotes.once") }}</th>
          <th scope="col" class="bc-money d-none" :class="withCustomer ? 'd-lg-table-cell' : 'd-md-table-cell'">
            {{ t("quotes.monthly") }}
          </th>
          <th scope="col">{{ t("quotes.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="q in quotes" :key="q.number" @click="open(q, $event)">
          <td>
            <component
              :is="opening(q) ? RouterLink : 'span'"
              :to="opening(q) ?? undefined"
              class="fw-semibold text-reset text-decoration-none"
              ><span class="text-nowrap">{{ q.number }}</span></component
            >
            <span v-if="!withCustomer" class="bc-cell-sub">{{ q.title }}</span>
            <span v-else class="bc-cell-sub"
              ><span class="d-none d-md-inline">{{ q.title }}</span
              ><span class="d-md-none">{{
                q.status !== "pending"
                  ? q.customer.name
                  : q.viewed_at
                    ? t("quotes.phoneViewed", { customer: q.customer.name, date: viewedOn(q) })
                    : t("quotes.phoneNotViewed", { customer: q.customer.name })
              }}</span></span
            >
          </td>
          <td v-if="withCustomer" class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="q.customer.name" />
              <span class="min-w-0">{{ q.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span v-if="!q.sent_on" class="text-body-secondary">{{ t("quotes.nothing") }}</span>
            <span v-else class="bc-num">{{ calendarDay(q.sent_on) }}</span>
          </td>
          <td class="d-none" :class="withCustomer ? 'd-lg-table-cell' : 'd-md-table-cell'">
            <span class="bc-num">{{ calendarDay(q.valid_until) }}</span>
            <template v-if="withCustomer && left(q) !== null">
              <span v-if="left(q)! <= 21" class="bc-cell-sub text-warning-emphasis">{{ soon(left(q)!) }}</span>
              <span v-else class="bc-cell-sub">{{ fromToday(q.valid_until, today) }}</span>
            </template>
          </td>
          <td class="bc-money">{{ words.amount(q.total, q.currency) }}</td>
          <td class="bc-money d-none" :class="withCustomer ? 'd-lg-table-cell' : 'd-md-table-cell'">
            <template v-if="q.monthly_total > 0">{{ words.amount(q.monthly_total, q.currency) }}</template>
            <span v-else class="text-body-secondary">{{ t("quotes.nothing") }}</span>
          </td>
          <td>
            <StatusBadge :status="words.stamp(q.status)">{{ words.status(q.status) }}</StatusBadge>
            <span v-if="q.status === 'pending'" class="bc-cell-sub text-nowrap d-none d-md-block">{{
              q.viewed_at ? t("quotes.viewedOn", { date: viewedOn(q) }) : t("quotes.notViewed")
            }}</span>
          </td>
        </tr>
        <tr v-if="quotes.length === 0">
          <td :colspan="withCustomer ? 7 : 6" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
