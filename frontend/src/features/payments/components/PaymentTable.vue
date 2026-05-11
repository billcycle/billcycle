<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { type Listed, receiptPDF } from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { receipted } from "@/features/payments/receipt";
import { calendarDay } from "@/utils/dates";

// A list of payments, as the drawing's: each one's number, with how it came under it ("Recorded by Sam Ortiz", "Paid
// online", "Autopay"); who it came from; the day it came in; how it came; what it paid towards invoices; the processing
// fee on top, a dash when there is none; and where it stands, with, under a bank payment still clearing, the day it
// should clear about ("Clears about Dec 10"), and under one its bank returned, in red, why. On a phone the list keeps
// the payment, the amount and the status, and the line under the number names the customer instead; the fee folds away
// first, as the drawing has it. A row opens the payment's page; the number is the link to it, for the keyboard.
//
// A customer's own list (withCustomer false), on their page's Payments tab, has no customer column, and folds the
// method away only on a phone and the fee below a laptop's width, as the drawing's tab has them; on a phone the line
// under the number starts with the day it came in. Its last column links each payment's receipt, as a PDF, once its
// money has come in; it folds away on a phone with the method.
const props = withDefaults(defineProps<{ payments: Listed[]; empty: string; withCustomer?: boolean }>(), {
  withCustomer: true,
});
const { t } = useI18n();
const words = usePaymentWords();
const router = useRouter();

// How each came, under its number: charged by autopay, by itself or when staff tried it now, which the payment's page
// says apart; paid online; charged by whom to the customer's saved card or bank account; or recorded by whom.
const came = (p: Listed): string => {
  if (p.autopay) {
    return t("payments.byAutopay");
  }
  if (!p.provider) {
    return t("payments.recordedBy", { who: p.recorded_by });
  }
  return p.recorded_by ? t("payments.chargedBy", { who: p.recorded_by }) : t("payments.paidOnline");
};

// The widths the method and the fee fold away below.
const methodCell = computed(() => (props.withCustomer ? "d-none d-lg-table-cell" : "d-none d-md-table-cell"));
const feeCell = computed(() => (props.withCustomer ? "d-none d-xl-table-cell" : "d-none d-lg-table-cell"));

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(p: Listed, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push({ name: "admin-payment", params: { number: p.number } });
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("payments.payment") }}</th>
          <th v-if="withCustomer" scope="col" class="d-none d-md-table-cell">{{ t("payments.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("payments.date") }}</th>
          <th scope="col" :class="methodCell">{{ t("payments.method") }}</th>
          <th scope="col" class="bc-money">{{ t("payments.amount") }}</th>
          <th scope="col" class="bc-money" :class="feeCell">{{ t("payments.fee") }}</th>
          <th scope="col">{{ t("payments.status") }}</th>
          <th v-if="!withCustomer" scope="col" class="d-none d-md-table-cell">
            <span class="visually-hidden">{{ t("payments.receipt") }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="p in payments" :key="p.number" @click="open(p, $event)">
          <td>
            <RouterLink
              :to="{ name: 'admin-payment', params: { number: p.number } }"
              class="fw-semibold text-reset text-decoration-none text-nowrap"
              >{{ p.number }}</RouterLink
            >
            <span v-if="withCustomer" class="bc-cell-sub"
              ><span class="d-none d-md-inline">{{ came(p) }}</span
              ><span class="d-md-none">{{ p.customer.name }}</span></span
            >
            <span v-else class="bc-cell-sub"
              ><span class="d-md-none">{{ calendarDay(p.received_on) }} · </span>{{ came(p) }}</span
            >
          </td>
          <td v-if="withCustomer" class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="p.customer.name" />
              <span class="min-w-0">{{ p.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ calendarDay(p.received_on) }}</span>
          </td>
          <td :class="methodCell"><MethodLine :way="p" /></td>
          <td class="bc-money">{{ words.amount(p.amount, p.currency) }}</td>
          <td class="bc-money" :class="feeCell">
            <span v-if="p.fee === 0" class="text-body-secondary">{{ t("payments.nothing") }}</span>
            <template v-else>{{ words.amount(p.fee, p.currency) }}</template>
          </td>
          <td>
            <StatusBadge v-bind="words.badge(p.status)">{{ words.status(p.status) }}</StatusBadge>
            <span v-if="p.clears_on" class="bc-cell-sub">{{
              t("payments.clearsAbout", { day: calendarDay(p.clears_on) })
            }}</span>
            <span v-else-if="p.failure" class="bc-cell-sub text-danger">{{ p.failure }}</span>
          </td>
          <td v-if="!withCustomer" class="d-none d-md-table-cell">
            <a v-if="receipted(p.status)" :href="receiptPDF(p.number)" target="_blank" rel="noopener" class="small"
              >{{ t("payments.receipt") }}<span class="visually-hidden">{{ " " + p.receipt }}</span></a
            >
          </td>
        </tr>
        <tr v-if="payments.length === 0">
          <td colspan="7" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
