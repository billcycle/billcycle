<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import { invoicePDF, type PaidInvoice } from "@/features/portal-invoices/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { calendarDay, monthAndYear } from "@/utils/dates";
import { money } from "@/utils/money";

// A customer's paid invoices, as the drawing's portal-invoices lists them under Paid: each invoice's number, what it is
// for, with the month of the run that made one a subscription issued under it ("January 2027"), the day it was paid
// with how under it, what it came to, and a link that saves its PDF. On a phone the list keeps the number, the day and
// the amount, as the drawing folds it: the invoice's own page has what it is for and its PDF.
//
// How it was paid is the payment's way, as the Payments page names it ("Visa ••4242", "Check 3134"), or account credit,
// or autopay, as drawn ("By autopay"), or how many payments it took when it took more than one, which its page lists.
// Each row opens the invoice; its number is the link to it, for the keyboard. A list with nothing in it says so
// (empty).
defineProps<{ invoices: PaidInvoice[]; empty: string }>();
const { t, locale } = useI18n();
const router = useRouter();
const words = usePaymentWords();

const opening = (inv: PaidInvoice): RouteLocationRaw => ({ name: "portal-invoice", params: { number: inv.number } });

// A click anywhere on a row opens it, but a click on a link in it is the link's own.
function open(inv: PaidInvoice, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(inv));
  }
}

// how is how an invoice was paid, under the day; nothing for one no payment is listed for.
function how(inv: PaidInvoice): string {
  if (inv.payments > 1) {
    return t("portalInvoices.inPayments", { n: inv.payments });
  }
  if (inv.payments !== 1) {
    return "";
  }
  if (inv.credit) {
    return t("portalInvoices.fromCredit");
  }
  return inv.autopay ? t("portalInvoices.byAutopay") : words.how(inv);
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("portal.invoice") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("portal.for") }}</th>
          <th scope="col">{{ t("portalInvoices.paidOn") }}</th>
          <th scope="col" class="bc-money">{{ t("portal.amount") }}</th>
          <th scope="col" class="d-none d-md-table-cell">
            <span class="visually-hidden">{{ t("portalInvoices.pdfColumn") }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="inv in invoices" :key="inv.number" @click="open(inv, $event)">
          <td>
            <RouterLink :to="opening(inv)" class="fw-semibold text-nowrap text-reset text-decoration-none">{{
              inv.number
            }}</RouterLink>
          </td>
          <td class="d-none d-md-table-cell">
            {{ inv.title }}
            <span v-if="inv.run_on" class="bc-cell-sub">{{ monthAndYear(inv.run_on, "long") }}</span>
          </td>
          <td>
            <span class="text-nowrap">{{ calendarDay(inv.paid_on) }}</span>
            <span v-if="how(inv)" class="bc-cell-sub">{{ how(inv) }}</span>
          </td>
          <td class="bc-money">{{ money(inv.total, inv.currency, locale) }}</td>
          <td class="d-none d-md-table-cell text-end">
            <a :href="invoicePDF(inv.number)" class="small text-nowrap"
              ><i class="bi bi-file-earmark-pdf" aria-hidden="true"></i> {{ t("portalInvoices.pdf")
              }}<span class="visually-hidden">{{ " " + inv.number }}</span></a
            >
          </td>
        </tr>
        <tr v-if="invoices.length === 0">
          <td colspan="5" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
