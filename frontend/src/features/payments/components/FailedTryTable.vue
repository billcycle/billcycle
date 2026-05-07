<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { FailedTry } from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { calendarDay, localDay } from "@/utils/dates";
import { upperFirst } from "@/utils/words";

// Autopay's tries the bank declined, as the drawing's Failed tab lists them, in Payments' columns: each one's number at
// its invoice ("ATT-2"), with what it is under it; whose invoice it is; the day it was made; the card or bank account
// it tried; what it tried to charge toward the invoice and the card fee on top; and «Failed», with what the bank said
// under it, in red, and who tried it now when staff did. On a phone the line under the number names the customer
// instead, and the fee folds away first, as a payment's row does. A row opens the try's page, which names the invoice;
// the number is the link to it, for the keyboard.
defineProps<{ tries: FailedTry[]; empty: string }>();
const { t } = useI18n();
const payWords = usePaymentWords();
const words = useTriesWords();
const router = useRouter();

const to = (tr: FailedTry) => ({
  name: "admin-payment-try",
  params: { invoice: tr.invoice, attempt: String(tr.attempt) },
});
const way = (tr: FailedTry) => ({ method: tr.method, reference: "", card: tr.card, bank: tr.bank, last4: tr.last4 });

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(tr: FailedTry, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push(to(tr));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("payments.payment") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("payments.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("payments.date") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("payments.method") }}</th>
          <th scope="col" class="bc-money">{{ t("payments.amount") }}</th>
          <th scope="col" class="bc-money d-none d-xl-table-cell">{{ t("payments.fee") }}</th>
          <th scope="col">{{ t("payments.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="tr in tries" :key="`${tr.invoice}:${tr.attempt}`" @click="open(tr, $event)">
          <td>
            <RouterLink :to="to(tr)" class="fw-semibold text-reset text-decoration-none text-nowrap"
              >ATT-{{ tr.attempt }}</RouterLink
            >
            <span class="bc-cell-sub"
              ><span class="d-none d-md-inline">{{ t("payments.failedList.what") }}</span
              ><span class="d-md-none">{{ tr.customer.name }}</span></span
            >
          </td>
          <td class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="tr.customer.name" />
              <span class="min-w-0">{{ tr.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ calendarDay(localDay(tr.at)) }}</span>
          </td>
          <td class="d-none d-lg-table-cell"><MethodLine :way="way(tr)" /></td>
          <td class="bc-money">{{ payWords.amount(tr.amount - tr.fee, tr.currency) }}</td>
          <td class="bc-money d-none d-xl-table-cell">
            <span v-if="tr.fee === 0" class="text-body-secondary">{{ t("payments.nothing") }}</span>
            <template v-else>{{ payWords.amount(tr.fee, tr.currency) }}</template>
          </td>
          <td>
            <StatusBadge v-bind="payWords.badge('failed')">{{ payWords.status("failed") }}</StatusBadge>
            <span class="bc-cell-sub text-danger">{{ upperFirst(words.result(tr)) }}</span>
          </td>
        </tr>
        <tr v-if="tries.length === 0">
          <td colspan="7" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
