<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid, stamped } from "@/features/invoices/paid";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { Issued, SubscriptionPage } from "@/features/subscriptions/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, longDay, monthAndYear } from "@/utils/dates";
import { money } from "@/utils/money";

// The invoices it issued, as the drawing's card: how many it issued this year, and what they came to, then the six
// newest, each with its number and the month it bills, the day it was issued, what it came to, when and how it was
// paid, autopay among the ways, and where it stands. One autopay is retrying says so in red where it would say when it
// was paid, with the next try, and is badged Retrying. A row opens the invoice, and its number is the link to it, for
// the keyboard; a draft it made for staff to send opens in the editor, for the roles that may change one, and is a row
// of words for the rest. When it issued more this year than are listed, the line under them leads to the customer's
// invoices, where every one is. Before its first run, the card says when that is and what it bills, with the setup a
// quote bills with it.
const props = defineProps<{ sub: SubscriptionPage }>();
const { t, locale } = useI18n();
const router = useRouter();
const session = useAdminSessionStore();
const invoiceWords = useInvoiceWords();
const paymentWords = usePaymentWords();

// shown is how many the card lists, as the drawing's does.
const shown = 6;
const rows = computed(() => props.sub.invoices.slice(0, shown));
const amount = (minor: number): string => money(minor, props.sub.currency, locale.value);
const first = computed(() => props.sub.next[0] ?? null);

const opening = (inv: Issued): RouteLocationRaw | null => {
  if (inv.number !== null) {
    return { name: "admin-invoice", params: { number: inv.number } };
  }
  return session.can("documents.write") ? { name: "admin-invoice-draft", params: { id: String(inv.id) } } : null;
};

// paidHow is how an invoice was paid, as the column's second line says it: the card or the way it came, autopay, or the
// customer's account credit.
const paidHow = (inv: Issued): string => {
  const w = inv.paid_with;
  if (!w) {
    return "";
  }
  if (w.credit) {
    return t("subscriptions.view.paidFromCredit");
  }
  return w.autopay ? t("subscriptions.view.paidByAutopay") : paymentWords.how(w);
};
const retrying = (inv: Issued): boolean => inv.autopay === "retrying" && inv.paid_on === "";

// standing is where an invoice stands as its badge says it, part paid among them, as the invoices' list badges it.
const standing = (inv: Issued): string =>
  partPaid({ status: inv.standing, total: inv.total, balance: inv.total - inv.amount_paid }) ? "partial" : inv.standing;

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(inv: Issued, event: MouseEvent): void {
  const to = opening(inv);
  if (to && !(event.target as Element).closest("a, button")) {
    void router.push(to);
  }
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("subscriptions.view.invoices") }}</h2>
        <p v-if="sub.this_year.count > 0" class="bc-sub">
          {{
            t(
              "subscriptions.view.thisYear",
              { n: sub.this_year.count, amount: amount(sub.this_year.total) },
              sub.this_year.count,
            )
          }}
        </p>
      </div>
    </div>
    <template v-if="rows.length > 0">
      <div class="table-responsive">
        <table class="table table-hover align-middle mb-0 bc-rows-open">
          <thead>
            <tr>
              <th scope="col">{{ t("invoices.invoice") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("invoices.issued") }}</th>
              <th scope="col" class="bc-money">{{ t("subscriptions.view.amount") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("subscriptions.view.paid") }}</th>
              <th scope="col">{{ t("invoices.status") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="inv in rows" :key="inv.id" @click="open(inv, $event)">
              <td>
                <RouterLink
                  v-if="opening(inv)"
                  :to="opening(inv)!"
                  class="fw-semibold text-reset text-decoration-none text-nowrap"
                  >{{ inv.number ?? t("subscriptions.view.draft") }}</RouterLink
                >
                <span v-else class="fw-semibold text-nowrap">{{ t("subscriptions.view.draft") }}</span>
                <span class="bc-cell-sub">{{ monthAndYear(inv.run_on, "long") }}</span>
              </td>
              <td class="d-none d-md-table-cell">
                <span class="bc-num">{{ calendarDay(inv.issued_on) }}</span>
              </td>
              <td class="bc-money">{{ amount(inv.total) }}</td>
              <td class="d-none d-md-table-cell">
                <template v-if="inv.paid_on">
                  <span class="bc-num">{{ calendarDay(inv.paid_on) }}</span>
                  <span v-if="paidHow(inv)" class="bc-cell-sub">{{ paidHow(inv) }}</span>
                </template>
                <span v-else-if="inv.standing === 'draft' || inv.standing === 'void'" class="text-body-secondary">{{
                  t("subscriptions.nothing")
                }}</span>
                <span v-else-if="retrying(inv)" class="text-danger">{{
                  inv.next_try
                    ? t("autopayTries.retryingNext", { day: calendarDay(inv.next_try) })
                    : t("autopayTries.retrying")
                }}</span>
                <span v-else class="text-body-secondary">{{ t("subscriptions.view.notYet") }}</span>
              </td>
              <td>
                <StatusBadge v-if="retrying(inv)" tone="warn">{{ t("autopayTries.retrying") }}</StatusBadge>
                <StatusBadge v-else :status="stamped(inv.standing)">{{
                  invoiceWords.status(standing(inv))
                }}</StatusBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div
        v-if="sub.this_year.count > rows.length"
        class="px-3 py-2 border-top small text-body-secondary"
        data-test="more"
      >
        {{ t("subscriptions.view.ofThisYear", { shown: rows.length, n: sub.this_year.count }, sub.this_year.count) }}
        ·
        <RouterLink :to="{ name: 'admin-customer-invoices', params: { slug: sub.customer.slug } }">{{
          t("subscriptions.view.seeAll")
        }}</RouterLink>
      </div>
    </template>
    <div v-else class="card-body">
      <EmptyState :title="t('subscriptions.view.noInvoices')" :level="3">
        <template v-if="first">
          {{
            t(first.once > 0 ? "subscriptions.view.firstInvoiceSetup" : "subscriptions.view.firstInvoice", {
              date: longDay(first.on),
              name: sub.name,
              amount: amount(first.amount - first.once),
              setup: amount(first.once),
            })
          }}
        </template>
      </EmptyState>
    </div>
  </div>
</template>
