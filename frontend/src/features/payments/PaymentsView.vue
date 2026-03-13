<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { getPayments, methods, periods, type Method, type When } from "@/features/payments/api";
import PaymentTable from "@/features/payments/components/PaymentTable.vue";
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
// The drawing's Failed, Clearing and Refunds tabs, its processing fee, provider and clearing figures, the Provider
// filter and Export join with what they show: payments through a provider, refunds and exports. Until then All is the
// one tab, and the figures leave the drawing's other three places empty.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const words = usePaymentWords();

const LIMIT = 50;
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
      <RouterLink :to="{ query: route.query }" class="nav-link active" aria-current="page">
        {{ t("payments.all") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.total)
        }}</span>
      </RouterLink>
    </nav>
  </div>
  <div class="row g-3 mb-4">
    <div class="col-sm-6 col-lg-3">
      <KpiTile v-bind="tile" />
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
