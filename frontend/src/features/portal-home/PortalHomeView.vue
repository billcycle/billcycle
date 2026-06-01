<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import StepsChart from "@/components/StepsChart.vue";
import { useLoad } from "@/composables/useLoad";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getPayments, receiptPDF, type TheirPayment } from "@/features/portal-payments/api";
import WaitingQuotes from "@/features/portal-home/components/WaitingQuotes.vue";
import { getQuotes } from "@/features/portal-quotes/api";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type Billing } from "@/stores/portalAccount";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay, dayAndYear, longDay } from "@/utils/dates";

// The customer's front page in the portal (the drawings' portal-home, layout B, where what they owe is in the account
// card beside it): their balance over the last twelve months, as the mark draws it, and the invoices to pay, the
// soonest due first, each opening the invoice, with All invoices; then side by side, their subscription and their last
// three payments, each with what they paid in all, the day and how ("autopay" for one autopay made, as drawn), and its
// receipt, with All payments. A customer who has not been sent an invoice yet is welcomed instead, with whose billing
// this is, and told that their invoices will show here.
//
// The Subscription card is the drawing's: the subscription's name, what each invoice bills before tax and how often,
// with the day of its next invoice ("$950.00 every month · next Jan 1, 2027"), or of its first before it starts, or the
// day it ends once the customer cancelled it, and where it stands, with Manage, which opens its page. A customer with
// several has them listed in one card, each name opening its page, and Manage opening the subscriptions (not drawn);
// those that ended are left out, and with none left, so is the card. It is read from what the frame was told for the
// account card, so says nothing until that is answered, or when it could not be.
//
// The frame asks where the customer stands, for the card; this page shows the rest of the same answer, and, if the
// server could not give it, says so with a way to ask again. The payments are the Payments page's list, read for the
// card; one that cannot be read leaves the card out, as the overview is about what is owed, and Payments says why.
//
// Each invoice that can be paid online has Pay beside it, which opens the Pay page with only that invoice ticked.
//
// Waiting for you, over To pay, lists the quotes waiting for the customer's answer, as Quotes has them, each by what it
// is for, its number, what it comes to once and every month, and the last day it is valid, with Review, which opens
// it. It is left out while none waits, or when they could not be read, as Quotes says why; a customer not yet invoiced
// has it over the welcome (not drawn), as a quote is often what comes first.
//
// What waits on later work is left out: the getting-started card of a new customer (its four steps are about payments,
// subscriptions and people).
const session = usePortalSessionStore();
const account = usePortalAccountStore();
const business = useBusinessStore();
const { t } = useI18n();

const words = usePaymentWords();
const subWords = useSubscriptionWords();

const payments = useLoad(() => getPayments());
onMounted(payments.load);

const waitingCount = usePortalQuotesStore();
const quotes = useLoad(async () => {
  const p = await getQuotes();
  waitingCount.count = p.waiting.length;
  return p;
});
onMounted(quotes.load);
const waiting = computed(() => quotes.data.value?.waiting ?? []);
const recent = computed(() => (payments.data.value?.payments ?? []).slice(0, 3));
// How a payment came, under its amount: by autopay, as the drawing says it, or its way.
const how = (p: TheirPayment): string => (p.autopay ? t("portalHome.byAutopay") : words.how(p));

type Sub = Billing["subscriptions"][number];
// The subscriptions the Subscription card shows: all but those that ended.
const subs = computed(() => (account.billing?.subscriptions ?? []).filter((s) => s.status !== "ended"));
const tab = (s: Sub) => standing({ status: s.status, cancelled: s.cancelled ?? null });
// subLine is a subscription's line under its name: what each invoice bills and how often, without the day of the month,
// as the drawing has it, and the day of its next invoice (its first before it starts) or the day it ends once
// cancelled, written with its year when that is not the business's year.
function subLine(s: Sub): string {
  const said = {
    amount: subWords.amount(s.amount, s.currency),
    every: subWords.everyAfter({ every_count: s.every_count, every_unit: s.every_unit, on_day: 0 }),
  };
  const year = new Date(Number(account.billing!.today.slice(0, 4)), 0, 1);
  if (s.cancelled) {
    return t("portalHome.subEnds", { ...said, day: calendarDay(s.cancelled.ends_on, year) });
  }
  if (s.next) {
    const day = calendarDay(s.next.on, year);
    return s.status === "scheduled"
      ? t("portalHome.subFirst", { ...said, day })
      : t("portalHome.subNext", { ...said, day });
  }
  return t("portalHome.subAlone", said);
}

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
    <WaitingQuotes v-if="waiting.length > 0" :quotes="waiting" class="mb-4" />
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
      <PortalInvoiceTable
        v-if="overview.open.length > 0"
        :invoices="overview.open"
        :today="overview.today"
        :payable="account.payableInvoice"
      />
      <p v-else class="text-body-secondary m-0 p-3">{{ t("portalHome.noneToPay") }}</p>
    </div>
    <div v-if="subs.length > 0 || recent.length > 0" class="mt-4">
      <div class="row g-4">
        <div v-if="subs.length > 0" class="col-md-6">
          <div class="card" data-test="subscription">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ subs.length === 1 ? t("portalHome.subscription") : t("portalHome.subscriptions") }}</h2>
              </div>
              <div class="bc-acts">
                <RouterLink
                  :to="
                    subs.length === 1
                      ? { name: 'portal-subscription', params: { id: subs[0]!.id } }
                      : { name: 'portal-subscriptions' }
                  "
                  class="btn btn-sm btn-outline-secondary"
                  >{{ t("portalHome.manage") }}</RouterLink
                >
              </div>
            </div>
            <div v-if="subs.length === 1" class="card-body">
              <div class="d-flex align-items-start gap-3">
                <span class="bc-org" aria-hidden="true"><i class="bi bi-arrow-repeat"></i></span>
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold">{{ subs[0]!.name }}</div>
                  <div class="small text-body-secondary">{{ subLine(subs[0]!) }}</div>
                </div>
                <StatusBadge :tone="subWords.tone(tab(subs[0]!))">{{ subWords.status(tab(subs[0]!)) }}</StatusBadge>
              </div>
            </div>
            <ul v-else class="list-group list-group-flush">
              <li v-for="s in subs" :key="s.id" class="list-group-item d-flex align-items-start gap-3">
                <span class="bc-org" aria-hidden="true"><i class="bi bi-arrow-repeat"></i></span>
                <div class="flex-grow-1 min-w-0">
                  <RouterLink
                    :to="{ name: 'portal-subscription', params: { id: s.id } }"
                    class="fw-semibold link-body-emphasis text-decoration-none"
                    >{{ s.name }}</RouterLink
                  >
                  <div class="small text-body-secondary">{{ subLine(s) }}</div>
                </div>
                <StatusBadge :tone="subWords.tone(tab(s))">{{ subWords.status(tab(s)) }}</StatusBadge>
              </li>
            </ul>
          </div>
        </div>
        <div v-if="recent.length > 0" class="col-md-6">
          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("portalHome.recentPayments") }}</h2>
              </div>
              <div class="bc-acts">
                <RouterLink :to="{ name: 'portal-payments' }" class="btn btn-sm btn-outline-secondary">{{
                  t("portalHome.allPayments")
                }}</RouterLink>
              </div>
            </div>
            <ul class="list-group list-group-flush">
              <li v-for="p in recent" :key="p.number" class="list-group-item d-flex align-items-center gap-3">
                <BrandMark :way="p" />
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold bc-money">{{ words.amount(p.amount + p.fee, p.currency) }}</div>
                  <div class="small text-body-secondary">
                    {{
                      t("portalHome.paidHow", {
                        day: dayAndYear(p.received_on),
                        how: how(p),
                      })
                    }}
                  </div>
                </div>
                <a :href="receiptPDF(p.number)" class="small text-nowrap"
                  >{{ t("portalHome.receipt") }}<span class="visually-hidden">{{ " " + p.receipt }}</span></a
                >
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </template>
  <template v-else-if="overview">
    <WaitingQuotes v-if="waiting.length > 0" :quotes="waiting" class="mb-4" />
    <div class="card">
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
</template>
