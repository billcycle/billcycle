<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";

import MethodLine from "@/features/payments/components/MethodLine.vue";
import { receiptPDF, receiptShown, type TheirPayment } from "@/features/portal-payments/api";
import { useBusinessStore } from "@/stores/business";
import { dayAndYear } from "@/utils/dates";
import { money } from "@/utils/money";

// A customer's payments, as the drawing's portal-payments lists them: the day each came in; its receipt, with the
// invoices it paid under it; how it came, with "Autopay" under one autopay made, and "Recorded by" the business under
// one staff recorded (a check, a transfer, cash); what it came to in all, with the card fee in it under that; and a link
// that saves its receipt. On a phone the list keeps the receipt and the amount, the day going under the receipt, as the
// drawing folds it; the invoices a payment paid wrap there between numbers, each kept whole, so that a payment of
// several keeps the amount in view.
//
// A row opens the receipt as its PDF, in a tab of its own, for the browser to show; the receipt's number is the link to
// it, for the keyboard. A list with nothing in it says so (empty).
defineProps<{ payments: TheirPayment[]; empty: string }>();
const { t, locale } = useI18n();
const business = useBusinessStore();

// A click anywhere on a row opens its receipt, but a click on a link in it is the link's own.
function open(p: TheirPayment, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    window.open(receiptShown(p.number), "_blank", "noopener");
  }
}

const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col" class="d-none d-md-table-cell">{{ t("portalPayments.date") }}</th>
          <th scope="col">{{ t("portalPayments.receipt") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("portalPayments.paidWith") }}</th>
          <th scope="col" class="bc-money">{{ t("portalPayments.amount") }}</th>
          <th scope="col" class="d-none d-md-table-cell">
            <span class="visually-hidden">{{ t("portalPayments.download") }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="p in payments" :key="p.number" @click="open(p, $event)">
          <td class="d-none d-md-table-cell">
            <span class="text-nowrap">{{ dayAndYear(p.received_on) }}</span>
          </td>
          <td>
            <a
              :href="receiptShown(p.number)"
              target="_blank"
              rel="noopener"
              class="fw-semibold text-nowrap text-reset text-decoration-none"
              >{{ p.receipt }}</a
            >
            <I18nT
              v-if="p.invoices.length > 0"
              keypath="portalPayments.forInvoices"
              tag="span"
              class="bc-cell-sub"
              scope="global"
            >
              <template #numbers>
                <template v-for="(n, i) in p.invoices" :key="n"
                  >{{ i > 0 ? ", " : "" }}<span class="text-nowrap">{{ n }}</span></template
                >
              </template>
            </I18nT>
            <span class="bc-cell-sub d-md-none">{{ dayAndYear(p.received_on) }}</span>
          </td>
          <td class="d-none d-md-table-cell">
            <MethodLine :way="p" />
            <span v-if="p.autopay" class="bc-cell-sub">{{ t("portalPayments.autopay") }}</span>
            <span v-else-if="p.by_hand && business.facts?.name" class="bc-cell-sub">{{
              t("portalPayments.recordedBy", { business: business.facts.name })
            }}</span>
          </td>
          <td class="bc-money">
            {{ amount(p.amount + p.fee, p.currency) }}
            <span v-if="p.fee > 0" class="bc-cell-sub">{{
              t(p.method === "paypal" ? "portalPayments.withPayPalFee" : "portalPayments.withFee", {
                fee: amount(p.fee, p.currency),
              })
            }}</span>
          </td>
          <td class="d-none d-md-table-cell text-end">
            <a :href="receiptPDF(p.number)" class="small text-nowrap"
              ><i class="bi bi-download" aria-hidden="true"></i> {{ t("portalPayments.receipt")
              }}<span class="visually-hidden">{{ " " + p.receipt }}</span></a
            >
          </td>
        </tr>
        <tr v-if="payments.length === 0">
          <td colspan="5" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
