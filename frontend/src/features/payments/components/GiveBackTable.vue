<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import { type ToGiveBack } from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { calendarDay } from "@/utils/dates";

// The money marked to give back, as Payments' Refunds tab lists it over the refunds until a refund takes it, in the
// columns of the payments list: the payment it is part of, with who marked it as they recorded the payment under it
// ("Marked by Sam Ortiz"); whose it is; the day the payment came in; how it came; and how much is to give back. On a
// phone the list keeps the payment and the amount, and the line under the number names the customer instead. A row
// opens the payment's page, where the refund is given; the number is the link to it, for the keyboard.
defineProps<{ marked: ToGiveBack[] }>();
const { t } = useI18n();
const words = usePaymentWords();
const router = useRouter();

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(m: ToGiveBack, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push({ name: "admin-payment", params: { number: m.payment } });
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
        </tr>
      </thead>
      <tbody>
        <tr v-for="m in marked" :key="m.payment" @click="open(m, $event)">
          <td>
            <RouterLink
              :to="{ name: 'admin-payment', params: { number: m.payment } }"
              class="fw-semibold text-reset text-decoration-none text-nowrap"
              >{{ m.payment }}</RouterLink
            >
            <span class="bc-cell-sub"
              ><span class="d-none d-md-inline">{{ t("payments.giveBackList.by", { who: m.recorded_by }) }}</span
              ><span class="d-md-none">{{ m.customer.name }}</span></span
            >
          </td>
          <td class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="m.customer.name" />
              <span class="min-w-0">{{ m.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ calendarDay(m.received_on) }}</span>
          </td>
          <td class="d-none d-lg-table-cell"><MethodLine :way="m" /></td>
          <td class="bc-money">{{ words.amount(m.amount, m.currency) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
