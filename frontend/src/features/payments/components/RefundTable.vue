<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import type { ListedRefund } from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { calendarDay } from "@/utils/dates";

// A list of refunds, as the drawing's Refunds tab has it: the payment each was of, with who gave it back under it ("By
// Sam Ortiz"); whose payment it was; the day it went back; where the money went; how much; and why, the note staff
// wrote or else the reason it was given for. Where the money went is the way a payment paid online came, with its mark,
// as the payments list names it: the card or bank account it was paid with, or PayPal; one recorded by hand, through no
// provider, was given back by hand, outside BillCycle, which the To column says, muted.
// On a phone the list keeps the payment and the amount, and the line under the number names the customer instead; from
// 768px it shows whose, the day and why, and where the money went from 992px, as drawn. A row opens the payment's page;
// the number is the link to it, for the keyboard. A credit note's credit given back is listed by the credit note, and
// opens it, as drawn.
defineProps<{ refunds: ListedRefund[]; empty: string }>();
const { t } = useI18n();
const words = usePaymentWords();
const router = useRouter();

const why = (r: ListedRefund): string => words.why(r);

// Where a row leads: the credit note whose credit went back, or else the payment.
const target = (r: ListedRefund) =>
  r.credit_note
    ? { name: "admin-credit-note", params: { number: r.credit_note } }
    : { name: "admin-payment", params: { number: r.payment } };

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(r: ListedRefund, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push(target(r));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("payments.refundList.refundOf") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("payments.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("payments.date") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("payments.refundList.to") }}</th>
          <th scope="col" class="bc-money">{{ t("payments.amount") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("payments.refundList.why") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(r, i) in refunds" :key="i" @click="open(r, $event)">
          <td>
            <RouterLink :to="target(r)" class="fw-semibold text-reset text-decoration-none text-nowrap">{{
              r.credit_note || r.payment
            }}</RouterLink>
            <span class="bc-cell-sub"
              ><span class="d-none d-md-inline">{{ t("payments.refundList.by", { who: r.refunded_by }) }}</span
              ><span class="d-md-none">{{ r.customer.name }}</span></span
            >
          </td>
          <td class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="r.customer.name" />
              <span class="min-w-0">{{ r.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ calendarDay(r.refunded_on) }}</span>
          </td>
          <td class="d-none d-lg-table-cell">
            <MethodLine v-if="r.provider" :way="r" />
            <span v-else class="text-body-secondary">{{ words.backTo(r) }}</span>
          </td>
          <td class="bc-money">{{ words.amount(r.amount, r.currency) }}</td>
          <td class="d-none d-md-table-cell">{{ why(r) }}</td>
        </tr>
        <tr v-if="refunds.length === 0">
          <td colspan="6" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
