<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import StepsChart from "@/components/StepsChart.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { longDay } from "@/utils/dates";

// The customer's front page in the portal (the drawings' portal-home, layout B, where what they owe is in the account
// card beside it): their balance over the last twelve months, as the mark draws it, and the invoices to pay, the
// soonest due first, each opening the invoice, with All invoices. A customer who has not been sent an invoice yet is
// welcomed instead, with whose billing this is, and told that their invoices will show here.
//
// The frame asks where the customer stands, for the card; this page shows the rest of the same answer, and, if the
// server could not give it, says so with a way to ask again.
//
// What waits on later work is left out: Waiting for you (quotes), Subscription, Recent payments, Pay beside each
// invoice, and the getting-started card of a new customer (its four steps are about payments, subscriptions and people).
const session = usePortalSessionStore();
const account = usePortalAccountStore();
const business = useBusinessStore();
const { t } = useI18n();

const first = computed(() => session.me?.person.first_name ?? "");
const customer = computed(() => session.me?.customer.name ?? "");
const overview = computed(() => account.overview);

const greeting = computed(() => {
  const welcome = overview.value?.invoiced === false;
  if (first.value) {
    return t(welcome ? "portalHome.welcome" : "portalHome.hello", { name: first.value });
  }
  return t(welcome ? "portalHome.welcomeNoName" : "portalHome.helloNoName");
});

const sub = computed(() => {
  const name = business.facts?.name ?? "";
  return overview.value?.invoiced === false && name
    ? t("portalHome.billsYou", { customer: customer.value, business: name })
    : customer.value;
});

// What the chart's line says after how it moves: since when they are late, when the next is due, or that all is paid.
// Being late comes first, even with another invoice still to come, as it is what most needs doing.
const outlook = computed(() => {
  const o = overview.value!;
  if (o.open.length === 0) {
    return t("portalHome.allPaid");
  }
  return o.overdue_since
    ? t("portalHome.overdueSince", { day: longDay(o.overdue_since) })
    : t("portalHome.nextDue", { day: longDay(o.next_due) });
});
</script>

<template>
  <PageHead :title="greeting" :sub="sub" />
  <div v-if="account.problem && !overview" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ account.problem }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="account.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-else-if="overview?.invoiced">
    <div class="card mb-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalHome.chartTitle") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <StepsChart :history="overview.history" :currency="overview.currency" :label="t('portalHome.chartTitle')" />
        <p class="small text-body-secondary mb-0 mt-1">{{ t("portalHome.upAndDown") }} {{ outlook }}</p>
      </div>
    </div>
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalHome.toPay") }}</h2>
        </div>
        <div class="bc-acts">
          <RouterLink :to="{ name: 'portal-invoices' }" class="btn btn-sm btn-outline-secondary">{{
            t("portalHome.allInvoices")
          }}</RouterLink>
        </div>
      </div>
      <PortalInvoiceTable v-if="overview.open.length > 0" :invoices="overview.open" :today="overview.today" />
      <p v-else class="text-body-secondary m-0 p-3">{{ t("portalHome.noneToPay") }}</p>
    </div>
  </template>
  <div v-else-if="overview" class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("portal.invoices") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <EmptyState :title="t('portal.noInvoices')" :level="3">
        {{
          business.facts?.name
            ? t("portal.noInvoicesBody", { business: business.facts.name })
            : t("portal.noInvoicesBodyNoName")
        }}
      </EmptyState>
    </div>
  </div>
</template>
