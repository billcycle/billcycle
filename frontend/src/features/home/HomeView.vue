<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, type RouteLocationRaw } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { getHome, type Other } from "@/features/home/api";
import HomeActivity from "@/features/home/components/HomeActivity.vue";
import HomeAging from "@/features/home/components/HomeAging.vue";
import HomeAttention from "@/features/home/components/HomeAttention.vue";
import HomeBilled from "@/features/home/components/HomeBilled.vue";
import HomeSetup from "@/features/home/components/HomeSetup.vue";
import { useSetup } from "@/features/home/composables/useSetup";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayInFull } from "@/utils/dates";
import { money } from "@/utils/money";

// Admin's home, where signing in lands. Until an invoice has gone out it is the first day's page: what is left to set
// up, for whoever may set it up; the four figures, at nothing, in the business's currency; and a card for the chart
// and one for what needs somebody, each saying how it fills. The Billed card's New invoice is for the roles that write
// invoices; the drawing's import beside it joins with importing.
//
// Once an invoice has gone out it is a normal day, as the drawing's is: a hello to whoever is signed in, with the date
// where the business is under it, Record payment for the roles that record payments and New invoice for those that
// write invoices. Then the four figures, each opening the list it counts: what the open invoices come to, and those
// overdue, in red while any are; what payments brought in over the last 30 days, opening Payments; and what recurs, at
// nothing until subscriptions, opening nothing until then. Under them, what each month of the year billed and collected
// beside what is owed by age, and what needs somebody beside the latest on Activity, for a role that may read it;
// without it Needs attention takes the row. Next runs join with subscriptions. The setup list stays on a normal day
// while a step is left, as on the first.
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const home = useLoad(getHome);
onMounted(home.load);
const setup = useSetup(home.data);
const billed = computed(() => home.data.value?.billed ?? false);

// The heading, which admin's bar ends with too, as the drawing's does; the tab says Home, as the route does. It waits
// for the answer, as which page it is depends on it, and greets somebody with no name by their username.
const heading = computed(() => {
  if (!home.data.value) {
    return t("home.title");
  }
  if (!billed.value) {
    return t("home.welcome");
  }
  const me = session.me;
  return t("home.hello", { name: me?.name.trim().split(/\s+/)[0] || me?.username || "" });
});
usePageCrumb(heading);

// Under the heading on a normal day, the date where the business is; on the first day, the business's name, and while
// setup is left to do, that it takes a few minutes.
const sub = computed(() => {
  const h = home.data.value;
  if (!h) {
    return "";
  }
  if (h.billed) {
    return dayInFull(h.today);
  }
  if (!setup.shown.value) {
    return h.business_name;
  }
  return h.business_name ? t("home.subSetup", { name: h.business_name }) : t("home.subSetupNoName");
});

interface Tile {
  label: string;
  value: string;
  sub: string;
  icon?: string;
  tone?: "" | "danger";
  to?: RouteLocationRaw;
  extra?: string[];
}
const tiles = computed<Tile[]>(() => {
  const h = home.data.value;
  if (!h) {
    return [];
  }
  const say = (minor: number, currency = h.currency): string => money(minor, currency, locale.value);
  const nothing = say(0);
  if (!h.billed) {
    return [
      { label: t("home.outstanding"), value: nothing, sub: t("home.noInvoices") },
      { label: t("home.overdue"), value: nothing, sub: t("home.nothingOverdue") },
      { label: t("home.collected"), value: nothing, sub: t("home.noPayments") },
      { label: t("home.recurring"), value: nothing, sub: t("home.noSubscriptions") },
    ];
  }
  const f = h.figures;
  // A line for each other currency with something in it, as the figure leaves it out.
  const others = (part: (o: Other) => number): string[] =>
    f.others.filter((o) => part(o) > 0).map((o) => t("home.plus", { amount: say(part(o), o.currency) }));
  const overdueElsewhere = f.others.some((o) => o.overdue > 0);
  return [
    {
      label: t("home.outstanding"),
      value: say(f.outstanding.total),
      sub: t("home.openInvoices", f.outstanding.count),
      icon: "receipt",
      to: { name: "admin-invoices" },
      extra: others((o) => o.outstanding),
    },
    {
      label: t("home.overdue"),
      value: say(f.overdue.total),
      // Nothing overdue is said only when nothing is, in any currency.
      sub:
        f.overdue.count > 0
          ? t("home.overdueSub", {
              invoices: t("home.invoices", f.overdue.count),
              days: t("home.days", f.oldest_days),
            })
          : overdueElsewhere
            ? ""
            : t("home.nothingOverdue"),
      icon: "exclamation-octagon",
      tone: f.overdue.count > 0 ? "danger" : "",
      to: { name: "admin-invoices", query: { status: "overdue" } },
      extra: others((o) => o.overdue),
    },
    {
      label: t("home.collected"),
      value: say(f.collected.total),
      sub: t("home.payments", f.collected.count),
      icon: "cash-coin",
      to: { name: "admin-payments" },
      extra: others((o) => o.collected),
    },
    { label: t("home.recurring"), value: nothing, sub: t("home.noSubscriptions"), icon: "arrow-repeat" },
  ];
});
</script>

<template>
  <PageHead v-if="home.data.value || home.error.value" :title="heading" :sub="sub">
    <template v-if="billed && (session.can('payments.record') || session.can('documents.write'))" #actions>
      <RouterLink
        v-if="session.can('payments.record')"
        :to="{ name: 'admin-payment-new' }"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("home.recordPayment") }}
      </RouterLink>
      <RouterLink
        v-if="session.can('documents.write')"
        :to="{ name: 'admin-invoice-new' }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("home.newInvoice") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="home.error.value" class="alert alert-danger" role="alert">{{ home.error.value }}</div>
  <template v-if="home.data.value">
    <HomeSetup v-if="setup.shown.value" class="mb-4" :steps="setup.steps.value" :done="setup.done.value" />
    <div class="bc-kpis">
      <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
    </div>
    <div v-if="billed" class="row g-4 mt-0">
      <div class="col-xl-8">
        <HomeBilled
          :figures="home.data.value.figures"
          :currency="home.data.value.currency"
          :today="home.data.value.today"
        />
      </div>
      <div class="col-xl-4">
        <HomeAging :figures="home.data.value.figures" :currency="home.data.value.currency" />
      </div>
      <div :class="session.can('records.read') ? 'col-xl-7' : 'col-12'">
        <HomeAttention :attention="home.data.value.attention" />
      </div>
      <div v-if="session.can('records.read')" class="col-xl-5">
        <HomeActivity />
      </div>
    </div>
    <div v-else class="row g-4 mt-0">
      <div class="col-lg-7">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("home.billed") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <EmptyState :title="t('home.noInvoices')" :level="3">
              {{ t("home.billedEmpty") }}
              <template v-if="session.can('documents.write')" #actions>
                <RouterLink
                  :to="{ name: 'admin-invoice-new' }"
                  class="btn btn-primary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("home.newInvoice") }}
                </RouterLink>
              </template>
            </EmptyState>
          </div>
        </div>
      </div>
      <div class="col-lg-5">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("home.attention") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <EmptyState :title="t('home.attentionNone')" :level="3">{{ t("home.attentionEmpty") }}</EmptyState>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
