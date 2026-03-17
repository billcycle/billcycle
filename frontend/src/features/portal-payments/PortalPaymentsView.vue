<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";

import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { statementPDF } from "@/features/portal-invoices/api";
import { getPayments } from "@/features/portal-payments/api";
import PortalPaymentTable from "@/features/portal-payments/components/PortalPaymentTable.vue";
import { money } from "@/utils/money";

// The customer's payments in the portal, as the drawing's portal-payments has them: under the head, what they paid
// this year, card fees in, as they saw it go, and in how many payments; then the Payments card, with the statement of
// their account a click away, listing every payment whose money came in, the latest first, each with its receipt.
//
// What waits on later work is left out: By autopay (subscriptions) and Card fees, with its line to a bank account
// (paying online: a payment recorded by hand has no fee), and the account credit card above the list (credit notes).
// A customer who has paid nothing yet is told their payments will show here.
const { t, locale } = useI18n();

const load = useLoad(() => getPayments());
onMounted(load.load);
const paying = computed(() => load.data.value);

// This year's figure in the customer's own currency, and a line for each other they paid in, as admin's tiles do.
const tile = computed(() => {
  const p = paying.value!;
  const [first, ...rest] = p.paid_this_year;
  return {
    label: t("portalPayments.paidThisYear"),
    icon: "cash-coin",
    value: first ? money(first.amount, first.currency, locale.value) : "",
    sub: t("portalPayments.count", { n: p.this_year }, p.this_year),
    extra: rest.map((s) => `+ ${money(s.amount, s.currency, locale.value)}`),
  };
});
</script>

<template>
  <PageHead :title="t('portalPayments.title')" :sub="t('portalPayments.sub')" />
  <div v-if="load.error.value && !paying" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="paying">
    <div class="row g-3 mb-4">
      <div class="col-sm-6 col-lg-4">
        <KpiTile v-bind="tile" />
      </div>
    </div>
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalPayments.list") }}</h2>
          <p class="bc-sub">{{ t("portalPayments.listSub") }}</p>
        </div>
        <div class="bc-acts">
          <a
            :href="statementPDF()"
            target="_blank"
            rel="noopener"
            class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalPayments.statement") }}
          </a>
        </div>
      </div>
      <PortalPaymentTable :payments="paying.payments" :empty="t('portalPayments.none')" />
    </div>
  </template>
</template>
