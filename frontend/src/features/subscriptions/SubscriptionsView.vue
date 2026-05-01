<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import {
  autopayings,
  getSubscription,
  getSubscriptions,
  sorts,
  tabs as tabIds,
  type Autopaying,
  type Listed,
  type Sort,
  type SubscriptionPage,
  type Sum,
  type Tab,
} from "@/features/subscriptions/api";
import SubscriptionTable from "@/features/subscriptions/components/SubscriptionTable.vue";
import { owedMonth, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, longDay, shortDay } from "@/utils/dates";
import { money } from "@/utils/money";

// Subscriptions: every subscription, the next to run first, a page at a time. All is every one; Active, those that run;
// Scheduled, those whose first run is still to come; Paused and Ended, those that do not run for now, or for good. A
// search finds words in what one bills for or its customer's name, and Sort puts the next to run first, the largest
// share of monthly recurring first, or the customers A to Z; ended ones come last in each. Autopay lists those autopay
// charges, or those emailed to pay. Each tab's count is how many it would list with the same search and Autopay. The
// tab, the search, Autopay and the order are in the address (?status=active&q=hosting&autopay=charged&sort=largest),
// so that coming back from a subscription finds the list as it was left.
//
// Over the list, on every tab, the drawing's figures, whatever the filters: monthly recurring, the share of a month of
// every active subscription, in the business's currency with any other apart under it, never converted, from how many
// active; what autopay collects of it, as a share of it, from how many of the active; and the next day any subscription
// runs, with how many invoices it makes and what they bill before tax. The line under the title says the same of
// monthly recurring, and how many autopay charges. With no subscription yet, the page says what one is rather than show
// an empty list.
//
// Cancelled lists those their customers cancelled in the portal that are yet to end, which Active counts too, and has
// a notice in place of the figures, as drawn: of the one, with what it leaves owed and Open, or of how many there are
// and the first to end. Monthly recurring counts them until they end, and its tile says how many there are.
//
// The drawing's Failing tab and figure join with what they name, as does Run log, with the runs it lists.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();

const LIMIT = 50;
const status = computed<Tab | "">(() =>
  tabIds.includes(route.query.status as Tab) ? (route.query.status as Tab) : "",
);
const sort = computed<Sort>(() => (sorts.includes(route.query.sort as Sort) ? (route.query.sort as Sort) : "next"));
const autopaying = computed<Autopaying | "">(() =>
  autopayings.includes(route.query.autopay as Autopaying) ? (route.query.autopay as Autopaying) : "",
);
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const canMake = computed(() => session.can("invoices.send"));

// The words typed go into the address a moment after typing stops, rather than at every key, and the list follows the
// address.
const words = ref(searched.value);
let typing: ReturnType<typeof setTimeout> | undefined;
watch(words, (typed) => {
  clearTimeout(typing);
  typing = setTimeout(() => changeQuery({ q: typed.trim() || undefined }), 250);
});
onBeforeUnmount(() => clearTimeout(typing));
// Back to an address with other words in it puts them in the box.
watch(searched, (q) => {
  if (q !== words.value.trim()) {
    words.value = q;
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
  getSubscriptions({
    status: status.value || undefined,
    q: searched.value,
    sort: sort.value === "next" ? undefined : sort.value,
    autopay: autopaying.value || undefined,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new tab, search or order starts at the first page, which is read once, whether or not the page changed.
watch([status, sort, searched, autopaying], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const amounts = (sums: Sum[]): string => sums.map((s) => money(s.amount, s.currency, locale.value)).join(" + ");
const share = (part: number, whole: number): string =>
  new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 0 }).format(
    whole > 0 ? part / whole : 0,
  );

// None at all, which the counts say with no search: every tab's count follows the search, and nothing else.
const none = computed(() => page.value !== null && !searched.value && page.value.counts.all === 0);

// Monthly recurring, in the business's currency and then each other one apart.
const recurring = computed(() => {
  const f = page.value?.figures;
  return f ? [{ currency: f.currency, amount: f.monthly }, ...f.others] : [];
});
const sub = computed(() => {
  const f = page.value?.figures;
  if (!f || none.value) {
    return "";
  }
  return t("subscriptions.sub", { amount: amounts(recurring.value), n: count(f.active), m: count(f.autopay_count) });
});

const tiles = computed(() => {
  const f = page.value?.figures;
  if (!f) {
    return [];
  }
  const next = f.next;
  return [
    {
      label: t("subscriptions.monthly"),
      value: money(f.monthly, f.currency, locale.value),
      sub:
        f.cancelled > 0 && f.cancelled_ends
          ? t("subscriptions.monthlySubCancelled", {
              n: count(f.active),
              m: count(f.cancelled),
              day: calendarDay(f.cancelled_ends),
            })
          : t("subscriptions.monthlySub", { n: count(f.active) }),
      icon: "arrow-repeat",
      extra: f.others.map((o) => `+ ${money(o.amount, o.currency, locale.value)}`),
    },
    {
      label: t("subscriptions.collected"),
      value: money(f.autopay_monthly, f.currency, locale.value),
      sub: t("subscriptions.collectedSub", {
        share: share(f.autopay_monthly, f.monthly),
        n: count(f.autopay_count),
        of: count(f.active),
      }),
      icon: "credit-card",
      extra: f.autopay_others.map((o) => `+ ${money(o.amount, o.currency, locale.value)}`),
    },
    {
      label: t("subscriptions.nextRun"),
      value: next ? calendarDay(next.on) : t("subscriptions.nothing"),
      sub: next
        ? t("subscriptions.nextRunSub", { n: count(next.count), amounts: amounts(next.amounts) }, next.count)
        : t("subscriptions.noNextRun"),
      icon: "calendar-event",
    },
  ];
});

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  return [
    { id: "", label: t("subscriptions.all"), count: counts?.all, query: keep },
    ...tabIds.map((s) => ({
      id: s,
      label: t(`subscriptions.statuses.${s}`),
      count: counts?.[s],
      query: { ...keep, status: s },
    })),
  ];
});

// ---- the Cancelled tab's notice
// Of the one cancelled, as drawn, with the invoice it leaves owed, read from its page; or of how many, and the first to
// end. It stands in for the figures, whatever the search.
const subWords = useSubscriptionWords();
const onCancelled = computed(() => status.value === "cancelled");
const lone = computed<Listed | null>(() => {
  const p = page.value;
  return onCancelled.value && p?.figures.cancelled === 1 && p.items.length === 1 ? p.items[0]! : null;
});
const lonePage = ref<SubscriptionPage | null>(null);
watch(lone, async (s) => {
  lonePage.value = null;
  if (!s) {
    return;
  }
  try {
    const one = await getSubscription(s.id);
    if (lone.value?.id === s.id) {
      lonePage.value = one;
    }
  } catch {
    // The notice says the rest without it.
  }
});
const notice = computed(() => {
  const f = page.value?.figures;
  if (!onCancelled.value || !f || f.cancelled === 0 || !f.cancelled_ends) {
    return null;
  }
  const s = lone.value;
  if (!s?.cancelled) {
    return {
      head: t("subscriptions.cancelledManyHead", { n: count(f.cancelled) }, f.cancelled),
      body: t("subscriptions.cancelledMany", { ends: longDay(f.cancelled_ends) }, f.cancelled),
      owed: null,
      open: null,
    };
  }
  const one = lonePage.value;
  const owed = one?.owed;
  const month = one ? owedMonth(one) : "";
  const amount = owed ? money(owed.payable, s.currency, locale.value) : "";
  return {
    head: t("subscriptions.cancelledOneHead", { customer: s.customer.name }),
    body: t("subscriptions.cancelledOne", {
      day: shortDay(s.cancelled.at),
      ends: longDay(s.cancelled.ends_on),
      period: subWords.period(s),
    }),
    // What it leaves owed is a sentence of its own, put together in the template so that its number is kept whole.
    owed: owed
      ? {
          key: month ? "subscriptions.cancelledOneOwed" : "subscriptions.cancelledOneOwedNumber",
          what: month ? t("subscriptions.owedMonth", { month }) : "",
          number: owed.number,
          amount,
        }
      : null,
    open: { name: "admin-subscription", params: { id: String(s.id) } },
  };
});

const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  return t("subscriptions.matched", { n: count(p.total), q: searched.value }, p.total);
});
</script>

<template>
  <PageHead :title="t('subscriptions.title')" :sub="sub">
    <template v-if="canMake && !none" #actions>
      <RouterLink
        :to="{ name: 'admin-subscription-new' }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("subscriptions.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div v-if="none" class="card">
    <div class="card-body">
      <EmptyState :title="t('subscriptions.none')">
        {{ t("subscriptions.noneMore") }}
        <template v-if="canMake" #actions>
          <RouterLink
            :to="{ name: 'admin-subscription-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("subscriptions.new") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else>
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('subscriptions.tabs')">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.label"
          :to="{ query: tab.query }"
          class="nav-link"
          :class="{ active: tab.id === status }"
          :aria-current="tab.id === status ? 'page' : undefined"
        >
          {{ tab.label }}
          <span v-if="tab.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
            count(tab.count)
          }}</span>
        </RouterLink>
      </nav>
    </div>
    <div v-if="notice" class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts" role="status">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ notice.head }}</b>
        {{ notice.body }}
        <!-- The number is kept whole, as drawn: a narrow window would break it at a hyphen. -->
        <I18nT v-if="notice.owed" :keypath="notice.owed.key" tag="span" scope="global">
          <template #what>{{ notice.owed.what }}</template>
          <template #number
            ><span class="text-nowrap">{{ notice.owed.number }}</span></template
          >
          <template #amount>{{ notice.owed.amount }}</template>
        </I18nT>
      </div>
      <div v-if="notice.open" class="flex-none bc-alert-act">
        <RouterLink :to="notice.open" class="btn btn-sm btn-outline-secondary">{{
          t("subscriptions.open")
        }}</RouterLink>
      </div>
    </div>
    <div v-else-if="tiles.length" class="row g-3 mb-4">
      <div v-for="tile in tiles" :key="tile.label" class="col-sm-6 col-lg-3">
        <KpiTile v-bind="tile" />
      </div>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="words"
            type="search"
            class="form-control"
            :placeholder="t('subscriptions.find')"
            :aria-label="t('subscriptions.find')"
          />
        </div>
      </div>
      <select
        :value="autopaying"
        class="form-select"
        :aria-label="t('subscriptions.autopayFilter')"
        @change="changeQuery({ autopay: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("subscriptions.autopayings.all") }}</option>
        <option value="charged">{{ t("subscriptions.autopayings.charged") }}</option>
        <option value="emailed">{{ t("subscriptions.autopayings.emailed") }}</option>
      </select>
      <select
        :value="sort"
        class="form-select"
        :aria-label="t('subscriptions.sort')"
        @change="
          changeQuery({
            sort:
              ($event.target as HTMLSelectElement).value === 'next'
                ? undefined
                : ($event.target as HTMLSelectElement).value,
          })
        "
      >
        <option v-for="s in sorts" :key="s" :value="s">{{ t(`subscriptions.sorts.${s}`) }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <SubscriptionTable :subscriptions="page.items" :empty="t('subscriptions.noMatch')" :today="page.today" />
      <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      <div v-else-if="matched" class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
