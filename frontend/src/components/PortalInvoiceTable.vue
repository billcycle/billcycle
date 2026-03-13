<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import type { OpenInvoice } from "@/stores/portalAccount";
import { calendarDay, fromToday } from "@/utils/dates";
import { money } from "@/utils/money";

// The invoices a customer has to pay, as the overview and the invoices page list them, the drawing's one table: each
// invoice's number, what it is for (left out on a phone), when it is due and how long that is from today (in red once it
// has passed), and what is left to pay of it. Each row opens the invoice; its number is the link to it, for the keyboard. Pay on
// each row joins with payments. A list that a search has left empty says so (empty).
defineProps<{ invoices: OpenInvoice[]; today: string; empty?: string }>();
const { t, locale } = useI18n();
const router = useRouter();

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
            <span class="bc-cell-sub" :class="{ 'text-danger': inv.due_on < today }">
              {{ fromToday(inv.due_on, today) }}
            </span>
          </td>
          <td class="bc-money">{{ money(inv.balance, inv.currency, locale) }}</td>
        </tr>
        <tr v-if="invoices.length === 0 && empty">
          <td colspan="4" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
