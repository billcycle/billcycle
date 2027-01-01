<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import StatusBadge from "@/components/StatusBadge.vue";
import type { Account, OpenInvoice } from "@/features/customers/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid } from "@/features/invoices/paid";
import { calendarDay, fromToday } from "@/utils/dates";
import { money } from "@/utils/money";

// The Overview's Open invoices, as the drawing's: each invoice the customer owes, the oldest due first. Each has its
// number, with what it is for under it, or on a phone when it is due and how far that is from today, as the dates'
// columns fold away. Then the days it was dated and is due, with how far the due day is from today under it; what is
// still owed of it, once payments have paid some; and where it stands, Part paid for one due that payments have paid
// some of, as the drawing badges it. One a bank payment is clearing towards, and not yet late, says so under its due
// day in blue, as the Invoices tab does, keeping its whole balance until the bank confirms it. A row opens the
// invoice, and its number is the link to it, for the keyboard. All invoices leads to the Invoices tab.
const props = defineProps<{ slug: string; account: Account }>();
const { t, locale } = useI18n();
const words = useInvoiceWords();
const router = useRouter();

const opening = (inv: OpenInvoice): RouteLocationRaw => ({ name: "admin-invoice", params: { number: inv.number } });
const when = (inv: OpenInvoice): string => fromToday(inv.due_on, props.account.today);

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(inv: OpenInvoice, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(inv));
  }
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.openTitle") }}</h2>
      </div>
      <div class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-customer-invoices', params: { slug } }"
          class="btn btn-sm btn-outline-secondary"
        >
          {{ t("customers.allInvoices") }}
        </RouterLink>
      </div>
    </div>
    <div class="table-responsive">
      <table class="table table-hover align-middle mb-0 bc-rows-open">
        <thead>
          <tr>
            <th scope="col">{{ t("invoices.invoice") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("invoices.issued") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("invoices.due") }}</th>
            <th scope="col" class="bc-money">{{ t("invoices.balance") }}</th>
            <th scope="col">{{ t("invoices.status") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="inv in account.open" :key="inv.number" @click="open(inv, $event)">
            <td>
              <RouterLink :to="opening(inv)" class="fw-semibold text-reset text-decoration-none text-nowrap">{{
                inv.number
              }}</RouterLink>
              <span class="bc-cell-sub"
                ><span class="d-none d-md-inline">{{ inv.title }}</span
                ><span class="d-md-none">{{
                  t("customers.dueWhen", { day: calendarDay(inv.due_on), when: when(inv) })
                }}</span></span
              >
            </td>
            <td class="d-none d-md-table-cell">
              <span class="bc-num">{{ calendarDay(inv.issued_on) }}</span>
            </td>
            <td class="d-none d-md-table-cell">
              <span class="bc-num">{{ calendarDay(inv.due_on) }}</span>
              <span v-if="inv.status === 'due' && inv.clearing > 0" class="bc-cell-sub text-primary">{{
                t("invoices.paymentClearing")
              }}</span>
              <span v-else class="bc-cell-sub">{{ when(inv) }}</span>
            </td>
            <td class="bc-money">{{ money(inv.balance, inv.currency, locale) }}</td>
            <td>
              <StatusBadge :status="inv.status">{{
                partPaid(inv) ? words.status("partial") : words.status(inv.status)
              }}</StatusBadge>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
