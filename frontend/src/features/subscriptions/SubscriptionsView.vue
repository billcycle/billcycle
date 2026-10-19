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
import { getInvoiceTries } from "@/features/payments/api";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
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
// an empty list, and offers New subscription to the roles that send invoices, which a subscription does, and the import
// from another system to those who may import (Admins).
//
// Cancelled lists those their customers cancelled in the portal that are yet to end, which Active counts too, and has
// a notice in place of the figures, as drawn: of the one, with what it leaves owed and Open, or of how many there are
// and the first to end. Monthly recurring counts them until they end, and its tile says how many there are.
//
// Failing, the last tab (?failing=1), lists the subscriptions autopay is failing for, with an invoice it is retrying,
// whatever their status, of those that run again: a cancelled or ended one's last invoice is still tried, as its own
// page says, but it makes no more for autopay to fail at. Its count follows the search like the others. The Failing
// figure counts them whatever the filters, and names whose is tried next; on the Failing tab a notice says that one's
// story in its place, the drawing's figures being the All tab's: when it was issued, how many times the bank declined
// it and in what words, the next two tries, and whether the contact was asked for a new card, read from the invoice's
// tries. Should several be failing, the notice is of the one tried next, as the figure is.
//
// Run log, beside New subscription, opens Activity on the subscriptions' area (?what=subscriptions), where every run,
// pause and change is, for a role that may read Activity.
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
const failing = computed(() => route.query.failing === "1");
const canMake = computed(() => session.can("invoices.send"));
const canImport = computed(() => session.can("settings.server"));
const canSeeActivity = computed(() => session.can("records.read"));
const tries = useTriesWords();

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
    failing: failing.value ? "1" : undefined,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new tab, search or order starts at the first page, which is read once, whether or not the page changed.
watch([status, sort, searched, autopaying, failing], () => {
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
    {
      label: t("subscriptions.failing"),
      value: count(f.failing),
      sub: f.soonest
        ? t("subscriptions.failingSub", { customer: f.soonest.customer, day: calendarDay(f.soonest.next) })
        : t("subscriptions.failingNone"),
      icon: "exclamation-triangle",
      tone: f.failing > 0 ? ("danger" as const) : ("" as const),
      to: { query: { failing: "1" } },
    },
  ];
});

// The Failing tab's notice: the story of the invoice tried next, from its tries.
const soonest = computed(() => (failing.value ? (page.value?.figures.soonest ?? null) : null));
const story = useLoad(() => (soonest.value ? getInvoiceTries(soonest.value.invoice) : Promise.resolve(null)));
watch(
  () => soonest.value?.invoice,
  (invoice) => {
    if (invoice) {
      void story.load();
    }
  },
);
const failingNotice = computed(() => {
  const s = soonest.value;
  const a = story.data.value;
  if (!s || !a || a.invoice !== s.invoice) {
    return null;
  }
  const last = tries.lastDeclined(a);
  const reason = last ? tries.reason(last) : "";
  // The subscription the invoice is of, which the Failing tab lists; the invoice itself should it be on a later page.
  const of = page.value?.items.find((i) => i.retrying?.invoice === s.invoice);
  return {
    lead: t("autopayTries.whose", {
      customer: s.customer,
      issued: calendarDay(s.issued_on),
      times: tries.times(s.tries),
    }),
    rest: [reason, tries.comesNext(s.next, s.then, a.contact || s.customer, a.asked, tries.failed(a))]
      .filter(Boolean)
      .join(" "),
    to: of
      ? { name: "admin-subscription", params: { id: String(of.id) } }
      : { name: "admin-invoice", params: { number: s.invoice } },
  };
});

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  delete keep.failing;
  return [
    { id: "", label: t("subscriptions.all"), count: counts?.all, query: keep },
    ...tabIds.map((s) => ({
      id: s,
      label: t(`subscriptions.statuses.${s}`),
      count: counts?.[s],
      query: { ...keep, status: s },
    })),
    { id: "failing", label: t("subscriptions.failing"), count: counts?.failing, query: { ...keep, failing: "1" } },
  ];
});
// The tab shown: Failing, or the status.
const current = computed(() => (failing.value ? "failing" : status.value));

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
    <template v-if="(canMake || canSeeActivity) && !none" #actions>
      <RouterLink
        v-if="canSeeActivity"
        :to="{ name: 'admin-activity', query: { what: 'subscriptions' } }"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        data-test="run-log"
      >
        <i class="bi bi-clock-history" aria-hidden="true"></i>{{ t("subscriptions.runLog") }}
      </RouterLink>
      <RouterLink
        v-if="canMake"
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
        <template v-if="canMake || canImport" #actions>
          <RouterLink
            v-if="canMake"
            :to="{ name: 'admin-subscription-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("subscriptions.new") }}
          </RouterLink>
          <RouterLink v-if="canImport" :to="{ name: 'admin-settings-data-import' }" class="btn btn-outline-secondary">
            {{ t("subscriptions.importElsewhere") }}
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
          :class="{ active: tab.id === current }"
          :aria-current="tab.id === current ? 'page' : undefined"
        >
          {{ tab.label }}
          <span v-if="tab.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
            count(tab.count)
          }}</span>
        </RouterLink>
      </nav>
    </div>
    <div
      v-if="failing && failingNotice"
      class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts mb-3"
      role="alert"
      data-test="failing-notice"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ failingNotice.lead }}:</b> {{ failingNotice.rest }}
      </div>
      <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <RouterLink class="btn btn-outline-secondary btn-sm" :to="failingNotice.to">{{
          t("autopayTries.open")
        }}</RouterLink>
      </div>
    </div>
    <div v-else-if="notice" class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts" role="status">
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
    <div v-else-if="tiles.length && !failing" class="row g-3 mb-4">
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
      <BasePager
        v-if="page.total > LIMIT || !matched"
        v-model:offset="offset"
        :total="page.total"
        :limit="LIMIT"
        what="subscriptions"
      />
      <div v-else class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
