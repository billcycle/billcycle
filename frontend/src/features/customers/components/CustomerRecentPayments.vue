<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed } from "@/features/payments/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { dayAndYear } from "@/utils/dates";

// The Overview's latest payments from a customer, as the drawing's card has them: the latest three, each with the mark
// of the way it came, what it brought in, with the processing fee on top of one paid online beside it, small and grey,
// in its provider's word ("+ $28.50 card fee", "+ $21.00 PayPal fee"), the day it came in with its year, its number and
// who recorded it, and where it stands, each opening its page; All payments leads to the Payments tab. The page leaves
// the card out while they have none.
defineProps<{ slug: string; payments: Listed[] }>();
const { t } = useI18n();
const words = usePaymentWords();

// How one came: by autopay, paid online, charged by whom to the customer's saved card or bank account, or recorded by
// whom, as the Payments list says it.
const came = (p: Listed): string => {
  if (p.autopay) {
    return t("customers.byAutopay");
  }
  if (!p.provider) {
    return t("customers.recordedBy", { who: p.recorded_by });
  }
  return p.recorded_by ? t("customers.chargedBy", { who: p.recorded_by }) : t("customers.paidOnline");
};
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.recentPayments") }}</h2>
      </div>
      <div class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-customer-payments', params: { slug } }"
          class="btn btn-sm btn-outline-secondary"
        >
          {{ t("customers.allPayments") }}
        </RouterLink>
      </div>
    </div>
    <div class="list-group list-group-flush">
      <RouterLink
        v-for="p in payments"
        :key="p.number"
        :to="{ name: 'admin-payment', params: { number: p.number } }"
        class="list-group-item list-group-item-action d-flex align-items-center gap-3"
      >
        <BrandMark :way="p" />
        <span class="flex-grow-1 min-w-0">
          <span class="d-block fw-semibold bc-money"
            >{{ words.amount(p.amount, p.currency)
            }}<span v-if="p.fee > 0" class="small text-body-secondary fw-normal">{{
              " " +
              t(p.method === "paypal" ? "customers.plusPayPalFee" : "customers.plusFee", {
                fee: words.amount(p.fee, p.currency),
              })
            }}</span></span
          >
          <span class="d-block small text-body-secondary">{{
            t("customers.paymentLine", {
              day: dayAndYear(p.received_on),
              number: p.number,
              how: came(p),
            })
          }}</span>
        </span>
        <StatusBadge v-bind="words.badge(p.status)">{{ words.status(p.status) }}</StatusBadge>
      </RouterLink>
    </div>
  </div>
</template>
