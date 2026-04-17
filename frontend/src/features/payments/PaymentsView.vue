<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { getPayments, getRefunds, methods, periods, type Method, type Sum, type When } from "@/features/payments/api";
import GiveBackTable from "@/features/payments/components/GiveBackTable.vue";
import PaymentTable from "@/features/payments/components/PaymentTable.vue";
import RefundTable from "@/features/payments/components/RefundTable.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";

// Payments: every payment that came in, the latest received first, a page at a time, as the drawing's All. A search
// finds words in the number, the reference or the customer's name, or a payment by its amount typed as one; Method
// narrows the list to one way they came, and When to the payments received in a period, this year until another is
// chosen. The line under the title counts the year's, whatever the filters, and says what came in over the last 30
// days, in each currency, the business's first; the figure over the list says the same with how many payments it was.
// The filters are in the address (?method=check&when=any-time&q=3134), so that coming back from a payment finds the list
// as it was left. Record a payment is for a role that may record them.
//
// Clearing (?show=pending) lists the bank payments the bank has yet to confirm, however long ago each started, under
// the drawing's alert, which says how many there are, what they are for, and what clearing means for their invoices.
// The tab counts them beside All, and so does the Clearing figure, in the drawing's fourth place, which opens it.
// Refunds (?show=refunds) lists every refund, the latest given back first, under what this year's came to, as the
// drawing's tab has it. Over them, in a card of its own, is the money marked to give back as payments were recorded,
// which the drawing's Record a payment says is listed under Refunds until it is returned: what it comes to, and each
// payment it is part of, the one waiting longest first, every one of them on every page of refunds, as each is
// something still to do. The tab counts them all, refunds and money to give back. Like the drawing's, neither tab has
// the figures or the filters, which are about every payment and stay in the address for coming back to All. The
// drawing's Failed tab, its processing fee and provider figures, the Provider filter and Export join with what they
// show: autopay's tries, the fees the providers keep, and exports. Until then the figures leave the drawing's second
// and third places empty.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const words = usePaymentWords();

const LIMIT = 50;
// The tabs but All, by the show each is at in the address.
const TABS = ["pending", "refunds"] as const;
type Tab = (typeof TABS)[number];
const showing = computed<Tab | "all">(() => TABS.find((tab) => tab === route.query.show) ?? "all");
const method = computed<Method | "">(() =>
  methods.includes(route.query.method as Method) ? (route.query.method as Method) : "",
);
const when = computed<When>(() =>
  periods.includes(route.query.when as When) ? (route.query.when as When) : "this-year",
);
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const canRecord = computed(() => session.can("payments.record"));

// The words typed go into the address a moment after typing stops, rather than at every key, and the list follows the
// address.
const typed = ref(searched.value);
let typing: ReturnType<typeof setTimeout> | undefined;
watch(typed, (now) => {
  clearTimeout(typing);
  typing = setTimeout(() => changeQuery({ q: now.trim() || undefined }), 250);
});
onBeforeUnmount(() => clearTimeout(typing));
// Back to an address with other words in it puts them in the box.
watch(searched, (q) => {
  if (q !== typed.value.trim()) {
    typed.value = q;
  }
});

function changeQuery(change: Record<string, string | undefined>): void {
  const query: LocationQuery = { ...route.query };
  for (const [key, value] of Object.entries(change)) {
    if (value === undefined) {
      delete query[key];
    } else {
      query[key] = value;
    }
  }
  void router.replace({ query });
}

const offset = ref(0);
const list = useLoad(() =>
  getPayments({
    q: searched.value,
    method: method.value || undefined,
    when: when.value === "this-year" ? undefined : when.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new search, method or period starts at the first page, which is read once, whether or not the page changed.
watch([method, when, searched], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

// The payments clearing and the refunds are each read when their tab is shown, from its first page each time it is:
// at once when it is there already, or by going back to it, which reads it.
const clearingOffset = ref(0);
const clearingList = useLoad(() => getPayments({ show: "pending", limit: LIMIT, offset: clearingOffset.value }));
const clearing = computed(() => clearingList.data.value);
const refundOffset = ref(0);
const refundList = useLoad(() => getRefunds({ limit: LIMIT, offset: refundOffset.value }));
const refunds = computed(() => refundList.data.value);
function firstPage(offset: Ref<number>, load: () => Promise<void>): void {
  if (offset.value === 0) {
    void load();
  } else {
    offset.value = 0;
  }
}
watch(
  showing,
  (now) => {
    if (now === "pending") {
      firstPage(clearingOffset, clearingList.load);
    } else if (now === "refunds") {
      firstPage(refundOffset, refundList.load);
    }
  },
  { immediate: true },
);
watch(clearingOffset, () => void clearingList.load());
watch(refundOffset, () => void refundList.load());
// The tabs keep the filters in the address, so that All comes back to the list as it was left.
const tabQuery = (show: Tab | undefined): LocationQuery => {
  const query: LocationQuery = { ...route.query };
  delete query.show;
  return show ? { ...query, show } : query;
};
const sums = (list: Sum[]): string => list.map((s) => money(s.amount, s.currency, locale.value)).join(" + ");
const refundedThisYear = computed(() =>
  t("payments.refundList.thisYear", { amount: sums(refunds.value?.this_year ?? []) }),
);
const toGiveBack = computed(() => t("payments.giveBackList.title", { amount: sums(refunds.value?.give_back ?? []) }));

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
// What came in over the last 30 days, in each currency, the business's first, which is there even at nothing:
// "$2,500.00 + CA$300.00".
const collected = computed(() => (page.value?.collected ?? []).map((s) => money(s.amount, s.currency, locale.value)));
const sub = computed(() => {
  const p = page.value;
  if (!p) {
    return "";
  }
  const year = t("payments.count", { n: count(p.this_year) }, p.this_year);
  const last =
    p.collected_count > 0
      ? t("payments.collectedSub", { amount: collected.value.join(" + ") })
      : t("payments.nothingCollected");
  return `${year} · ${last}`;
});
const tile = computed(() => {
  const p = page.value;
  return {
    label: t("payments.collected"),
    icon: "cash-coin",
    value: collected.value[0] ?? "",
    sub: t("payments.collectedCount", { n: count(p?.collected_count ?? 0) }, p?.collected_count ?? 0),
    extra: collected.value.slice(1).map((amount) => `+ ${amount}`),
  };
});
// What the bank payments clearing are for, in each currency, the business's first, as the tile and the tab's alert say
// it.
const clearingSums = computed(() => (page.value?.clearing ?? []).map((s) => money(s.amount, s.currency, locale.value)));
const clearingTile = computed(() => {
  const n = page.value?.clearing_count ?? 0;
  return {
    label: t("payments.clearing"),
    icon: "hourglass-split",
    value: clearingSums.value[0] ?? "",
    sub: t("payments.clearingCount", { n: count(n) }, n),
    extra: clearingSums.value.slice(1).map((amount) => `+ ${amount}`),
    to: { query: tabQuery("pending") },
  };
});
// The Clearing tab's alert says what its own page was sent with, so that it and the list under it agree, leaving out a
// currency with nothing clearing in it.
const clearingTitle = computed(() => {
  const p = clearing.value;
  const n = p?.clearing_count ?? 0;
  const amount = (p?.clearing ?? [])
    .filter((s) => s.amount > 0)
    .map((s) => money(s.amount, s.currency, locale.value))
    .join(" + ");
  return t("payments.clearingList.title", { n: count(n), amount }, n);
});

const filtered = computed(() => Boolean(searched.value || method.value || when.value !== "this-year"));
const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  return t("payments.matched", { n: count(p.total), q: searched.value }, p.total);
});
</script>

<template>
  <PageHead :title="t('payments.title')" :sub="sub">
    <template v-if="canRecord" #actions>
      <RouterLink :to="{ name: 'admin-payment-new' }" class="btn btn-primary d-inline-flex align-items-center gap-2">
        <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("payments.record") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('payments.tabs')">
      <RouterLink
        :to="{ query: tabQuery(undefined) }"
        class="nav-link"
        :class="{ active: showing === 'all' }"
        :aria-current="showing === 'all' ? 'page' : undefined"
      >
        {{ t("payments.all") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.total)
        }}</span>
      </RouterLink>
      <RouterLink
        :to="{ query: tabQuery('pending') }"
        class="nav-link"
        :class="{ active: showing === 'pending' }"
        :aria-current="showing === 'pending' ? 'page' : undefined"
      >
        {{ t("payments.clearing") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.clearing_count)
        }}</span>
      </RouterLink>
      <RouterLink
        :to="{ query: tabQuery('refunds') }"
        class="nav-link"
        :class="{ active: showing === 'refunds' }"
        :aria-current="showing === 'refunds' ? 'page' : undefined"
      >
        {{ t("payments.refunds") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.refunds)
        }}</span>
      </RouterLink>
    </nav>
  </div>
  <template v-if="showing === 'pending'">
    <div v-if="clearingList.error.value" class="alert alert-danger" role="alert">{{ clearingList.error.value }}</div>
    <template v-if="clearing">
      <div
        v-if="clearing.clearing_count > 0"
        class="alert alert-info d-flex gap-2 align-items-start mb-3"
        role="status"
      >
        <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ clearingTitle }}</b> {{ t("payments.clearingList.line") }}
        </div>
      </div>
      <div class="card">
        <PaymentTable :payments="clearing.items" :empty="t('payments.clearingList.none')" />
        <BasePager
          v-if="clearing.total > LIMIT"
          v-model:offset="clearingOffset"
          :total="clearing.total"
          :limit="LIMIT"
        />
      </div>
    </template>
  </template>
  <template v-else-if="showing === 'refunds'">
    <div v-if="refundList.error.value" class="alert alert-danger" role="alert">{{ refundList.error.value }}</div>
    <div v-if="refunds?.to_give_back.length" class="card mb-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ toGiveBack }}</h2>
          <p class="bc-sub">{{ t("payments.giveBackList.line") }}</p>
        </div>
      </div>
      <GiveBackTable :marked="refunds.to_give_back" />
    </div>
    <div v-if="refunds" class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ refundedThisYear }}</h2>
          <p class="bc-sub">{{ t("payments.refundList.line") }}</p>
        </div>
      </div>
      <RefundTable :refunds="refunds.items" :empty="t('payments.refundList.none')" />
      <BasePager v-if="refunds.total > LIMIT" v-model:offset="refundOffset" :total="refunds.total" :limit="LIMIT" />
    </div>
  </template>
  <template v-else>
    <div class="row g-3 mb-4">
      <div class="col-sm-6 col-lg-3">
        <KpiTile v-bind="tile" />
      </div>
      <div class="col-sm-6 col-lg-3 offset-lg-6">
        <KpiTile v-bind="clearingTile" />
      </div>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="typed"
            type="search"
            class="form-control"
            :placeholder="t('payments.find')"
            :aria-label="t('payments.find')"
          />
        </div>
      </div>
      <select
        :value="method"
        class="form-select"
        :aria-label="t('payments.method')"
        @change="changeQuery({ method: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("payments.anyMethod") }}</option>
        <option v-for="m in methods" :key="m" :value="m">{{ words.methodName(m) }}</option>
      </select>
      <select
        :value="when"
        class="form-select"
        :aria-label="t('payments.when')"
        @change="
          changeQuery({
            when:
              ($event.target as HTMLSelectElement).value === 'this-year'
                ? undefined
                : ($event.target as HTMLSelectElement).value,
          })
        "
      >
        <option v-for="p in periods" :key="p" :value="p">{{ t(`payments.periods.${p}`) }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <PaymentTable :payments="page.items" :empty="filtered ? t('payments.noMatch') : t('payments.noneThisYear')" />
      <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      <div v-else-if="matched" class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
