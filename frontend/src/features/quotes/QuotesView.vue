<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery, type RouteLocationRaw } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { getQuotes, periods, type Figure, type Standing, type Sum, type When } from "@/features/quotes/api";
import QuoteTable from "@/features/quotes/components/QuoteTable.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useWaitingQuotesStore } from "@/stores/waitingQuotes";

// Quotes: every quote, the latest dated first, a page at a time, as the drawing's. All is every one; Drafts, those not
// sent yet; Pending, those waiting on their customer, the soonest to run out first; Approved and Declined, those
// answered; and Expired, those that ran out unanswered. A search finds words in the number, what the quote is for or
// the customer's name, or a quote by what it comes to once or every month typed as an amount; Customer narrows the list
// to one customer's, and When to the quotes dated in a period, this year until another is chosen. Each tab's count is
// how many it would list with the same search, customer and period; the line under the title counts the year's, and
// how many of them were approved, whatever the filters. The tab and the filters are in the address
// (?status=pending&customer=northwind-cycles&when=last-year&q=portal), so that coming back to the list finds it as it
// was left.
//
// Over All, the drawing's figures, whatever the filters, each in the business's currency with any other apart under
// it, never converted: what waits on customers, once and every month, which opens Pending; what was approved this year,
// once; the approval rate, of this year's quotes approved, declined or run out; and how many drafts there are, naming
// the newest. Over Pending, while any wait, the drawing's notice says what they come to. Its sentence on reminders
// joins with them.
//
// With no quote yet, the page says what a quote is rather than show an empty list: no customer has one, which the
// Customer filter's choices say whatever the filters. New quote, and the newest draft the Drafts figure names, open
// the editor, for a role that may write quotes.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useQuoteWords();
const waiting = useWaitingQuotesStore();
const session = useAdminSessionStore();
const canWrite = computed(() => session.can("documents.write"));

const LIMIT = 50;
const TABS: Standing[] = ["draft", "pending", "approved", "declined", "expired"];
// The tab the address names, or "" for All.
const status = computed<Standing | "">(() =>
  TABS.includes(route.query.status as Standing) ? (route.query.status as Standing) : "",
);
const customer = computed(() => (typeof route.query.customer === "string" ? route.query.customer : ""));
const when = computed<When>(() =>
  periods.includes(route.query.when as When) ? (route.query.when as When) : "this-year",
);
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));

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
  getQuotes({
    status: status.value || undefined,
    customer: customer.value || undefined,
    q: searched.value,
    when: when.value === "this-year" ? undefined : when.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new tab, search, customer or period starts at the first page, which is read once, whether or not the page changed.
watch([status, customer, when, searched], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());
// What waits on customers, as the figures count it, is what the rail counts beside Quotes.
watch(page, (p) => {
  if (p) {
    waiting.count = p.figures.waiting.count;
  }
});

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const quotes = (n: number): string => t("quotes.count", { n: count(n) }, n);
const none = computed(() => page.value !== null && page.value.customers.length === 0);
const sub = computed(() => {
  const p = page.value;
  if (!p || none.value) {
    return "";
  }
  return t("quotes.sub", { quotes: quotes(p.counts.this_year), approved: count(p.figures.approved.count) });
});

// What quotes bill every month, in each currency they bill anything in; "" when they bill nothing monthly.
const monthly = (sums: Sum[]): string => words.amounts(sums.filter((s) => s.amount > 0));
// tile is a figure as a tile shows it: what it comes to once in the business's currency, which always leads, and in
// any other under it.
function tile(label: string, icon: string, f: Figure, sub: string, to: RouteLocationRaw | null = null) {
  const [first, ...others] = f.once;
  return {
    label,
    icon,
    value: first ? words.amount(first.amount, first.currency) : "",
    sub,
    extra: others.map((o) => `+ ${words.amount(o.amount, o.currency)}`),
    to,
  };
}
const tiles = computed(() => {
  const f = page.value?.figures;
  if (!f) {
    return [];
  }
  const perMonth = monthly(f.waiting.monthly);
  const rate = new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 0 });
  return [
    tile(
      t("quotes.waiting"),
      "hourglass-split",
      f.waiting,
      perMonth
        ? t("quotes.waitingSub", { quotes: quotes(f.waiting.count), monthly: perMonth })
        : quotes(f.waiting.count),
      { name: "admin-quotes", query: { status: "pending" } },
    ),
    tile(
      t("quotes.approvedYear"),
      "check2-circle",
      f.approved,
      t("quotes.approvedSub", { quotes: quotes(f.approved.count) }),
    ),
    {
      label: t("quotes.rate"),
      icon: "graph-up",
      value: f.decided > 0 ? rate.format(f.approved.count / f.decided) : t("quotes.nothing"),
      sub:
        f.decided > 0
          ? t("quotes.rateSub", { approved: count(f.approved.count), decided: count(f.decided) })
          : t("quotes.noneDecided"),
    },
    {
      label: t("quotes.draftsTile"),
      icon: "pencil",
      value: count(f.drafts),
      sub: f.newest ? t("quotes.newest", { number: f.newest.number, customer: f.newest.customer.name }) : "",
      to: f.newest && canWrite.value ? { name: "admin-quote-edit", params: { number: f.newest.number } } : null,
    },
  ];
});

// The notice over Pending: what every quote waiting comes to, whatever the filters.
const waitingNotice = computed(() => {
  const w = page.value?.figures.waiting;
  if (!w || w.count === 0) {
    return "";
  }
  const some = w.once.filter((s) => s.amount > 0);
  const once = words.amounts(some.length > 0 ? some : w.once.slice(0, 1));
  const perMonth = monthly(w.monthly);
  return perMonth
    ? t("quotes.waitingNotice", { quotes: quotes(w.count), once, monthly: perMonth })
    : t("quotes.waitingNoticeOnce", { quotes: quotes(w.count), once });
});

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  return [
    { id: "", label: t("quotes.all"), count: counts?.all, query: keep },
    { id: "draft", label: t("quotes.drafts"), count: counts?.draft, query: { ...keep, status: "draft" } },
    { id: "pending", label: t("quotes.pendingTab"), count: counts?.pending, query: { ...keep, status: "pending" } },
    { id: "approved", label: t("quotes.approvedTab"), count: counts?.approved, query: { ...keep, status: "approved" } },
    { id: "declined", label: t("quotes.declinedTab"), count: counts?.declined, query: { ...keep, status: "declined" } },
    { id: "expired", label: t("quotes.expiredTab"), count: counts?.expired, query: { ...keep, status: "expired" } },
  ];
});

// The customers the filter offers, with the one in the address among them even when it has no quotes, so that the
// filter still says whose list it is.
const customers = computed(() => {
  const offered = page.value?.customers ?? [];
  if (customer.value && !offered.some((c) => c.slug === customer.value)) {
    return [...offered, { slug: customer.value, name: customer.value }];
  }
  return offered;
});

const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  return t("quotes.matched", { n: count(p.total), q: searched.value }, p.total);
});
</script>

<template>
  <PageHead :title="t('quotes.title')" :sub="sub">
    <template v-if="canWrite && !none" #actions>
      <RouterLink :to="{ name: 'admin-quote-new' }" class="btn btn-primary d-inline-flex align-items-center gap-2">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("quotes.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div v-if="none" class="card">
    <div class="card-body">
      <EmptyState :title="t('quotes.none')">
        {{ t("quotes.noneMore") }}
        <template v-if="canWrite" #actions>
          <RouterLink :to="{ name: 'admin-quote-new' }" class="btn btn-primary d-inline-flex align-items-center gap-2">
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("quotes.new") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else-if="page">
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('quotes.tabs')">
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
    <div v-if="status === ''" class="mb-4">
      <div class="bc-kpis">
        <KpiTile v-for="x in tiles" :key="x.label" v-bind="x" />
      </div>
    </div>
    <div
      v-else-if="status === 'pending' && waitingNotice"
      class="alert alert-info d-flex gap-2 align-items-start mb-3"
      role="status"
    >
      <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
      <I18nT keypath="quotes.waitingReminder" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #waiting
          ><b>{{ waitingNotice }}</b></template
        >
        <template #link>
          <RouterLink :to="{ name: 'admin-settings-invoicing' }">{{ t("quotes.waitingReminderLink") }}</RouterLink>
        </template>
      </I18nT>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="typed"
            type="search"
            class="form-control"
            :placeholder="t('quotes.find')"
            :aria-label="t('quotes.find')"
          />
        </div>
      </div>
      <select
        :value="customer"
        class="form-select"
        :aria-label="t('quotes.customer')"
        @change="changeQuery({ customer: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("quotes.allCustomers") }}</option>
        <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
      </select>
      <select
        :value="when"
        class="form-select"
        :aria-label="t('quotes.when')"
        @change="
          changeQuery({
            when:
              ($event.target as HTMLSelectElement).value === 'this-year'
                ? undefined
                : ($event.target as HTMLSelectElement).value,
          })
        "
      >
        <option v-for="p in periods" :key="p" :value="p">{{ t(`quotes.periods.${p}`) }}</option>
      </select>
    </div>
    <div class="card">
      <QuoteTable :quotes="page.items" :empty="t('quotes.noMatch')" :today="page.today" />
      <BasePager
        v-if="page.total > LIMIT || !matched"
        v-model:offset="offset"
        :total="page.total"
        :limit="LIMIT"
        what="quotes"
      />
      <div v-else class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
