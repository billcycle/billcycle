<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import type { OpenInvoice } from "@/stores/portalAccount";
import { calendarDay, fromToday } from "@/utils/dates";
import { money } from "@/utils/money";

// The invoices a customer has to pay, as the overview and the invoices page list them, the drawing's one table: each
// invoice's number, what it is for (left out on a phone), when it is due and how long that is from today (in red once it
// has passed), and what is left to pay of it. One a bank payment is clearing towards says so under its due day while
// it is not late, in blue, as admin's list does, keeping its whole balance until the bank answers. Each row opens the
// invoice; its number is the link to it, for the keyboard. A list that a search has left empty says so (empty).
//
// An invoice that can be paid online (payable) has Pay at the end of its row, which opens the Pay page with only that
// invoice ticked; on a phone the column is left out, as the drawing has it, and the invoice's own page has Pay.
const props = defineProps<{
  invoices: OpenInvoice[];
  today: string;
  empty?: string;
  payable?: (number: string) => boolean;
}>();
const { t, locale } = useI18n();
const router = useRouter();

const paying = computed(() => !!props.payable && props.invoices.some((inv) => props.payable!(inv.number)));

const opening = (inv: OpenInvoice): RouteLocationRaw => ({ name: "portal-invoice", params: { number: inv.number } });

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(inv: OpenInvoice, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(inv));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("portal.invoice") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("portal.for") }}</th>
          <th scope="col">{{ t("portal.due") }}</th>
          <th scope="col" class="bc-money">{{ t("portal.amount") }}</th>
          <th v-if="paying" scope="col" class="d-none d-md-table-cell">
            <span class="visually-hidden">{{ t("portal.payColumn") }}</span>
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
          <td class="d-none d-md-table-cell">{{ inv.title }}</td>
          <td>
            <span class="bc-num">{{ calendarDay(inv.due_on) }}</span>
            <span v-if="inv.clearing > 0 && inv.due_on >= today" class="bc-cell-sub text-primary">
              {{ t("portal.clearing") }}
            </span>
            <span v-else class="bc-cell-sub" :class="{ 'text-danger': inv.due_on < today }">
              {{ fromToday(inv.due_on, today) }}
            </span>
          </td>
          <td class="bc-money">{{ money(inv.balance, inv.currency, locale) }}</td>
          <td v-if="paying" class="d-none d-md-table-cell text-end">
            <RouterLink
              v-if="payable!(inv.number)"
              :to="{ name: 'portal-pay', query: { invoice: inv.number } }"
              class="btn btn-sm btn-outline-primary"
              >{{ t("portal.pay") }}<span class="visually-hidden">{{ " " + inv.number }}</span></RouterLink
            >
          </td>
        </tr>
        <tr v-if="invoices.length === 0 && empty">
          <td :colspan="paying ? 5 : 4" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
