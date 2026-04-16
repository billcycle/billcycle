<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import type { Credit } from "@/features/payments/api";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// A customer's Credit tab: their account credit, in a card of its own. With some, each payment that holds credit, the
// oldest first, the order it is spent in, by its number, which leads to it, the day its money came in, under the number
// on a phone, and how much of it is left; and what they come to, in the foot. Without any, the drawing's empty state,
// which says where credit comes from; credit notes, and New credit note, join it once they are built.
defineProps<{ name: string; credit: Credit }>();
const { t, locale } = useI18n();
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.accountCredit.title") }}</h2>
        <p v-if="credit.amount > 0" class="bc-sub">{{ t("customers.accountCredit.sub") }}</p>
      </div>
    </div>
    <div v-if="credit.amount > 0" class="table-responsive">
      <table class="table table-hover align-middle mb-0">
        <thead>
          <tr>
            <th scope="col">{{ t("customers.accountCredit.payment") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("customers.accountCredit.received") }}</th>
            <th scope="col" class="bc-money">{{ t("customers.accountCredit.credit") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in credit.from" :key="p.number">
            <td>
              <RouterLink
                :to="{ name: 'admin-payment', params: { number: p.number } }"
                class="fw-semibold text-reset text-decoration-none text-nowrap"
                >{{ p.number }}</RouterLink
              >
              <span class="bc-cell-sub d-md-none">{{ calendarDay(p.received_on) }}</span>
            </td>
            <td class="d-none d-md-table-cell">
              <span class="bc-num">{{ calendarDay(p.received_on) }}</span>
            </td>
            <td class="bc-money">{{ money(p.amount, credit.currency, locale) }}</td>
          </tr>
        </tbody>
        <tfoot class="bc-admin-foot">
          <tr>
            <td>{{ t("customers.accountCredit.total") }}</td>
            <td class="d-none d-md-table-cell"></td>
            <td class="bc-money fw-bold">{{ money(credit.amount, credit.currency, locale) }}</td>
          </tr>
        </tfoot>
      </table>
    </div>
    <div v-else class="card-body">
      <EmptyState :title="t('customers.accountCredit.none')" :level="3">
        {{ t("customers.accountCredit.noneMore", { name }) }}
      </EmptyState>
    </div>
  </div>
</template>
