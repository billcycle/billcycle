<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import BasePanel from "@/components/BasePanel.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { app } from "@/content/app";
import {
  getActivity,
  getChoices,
  getEntry,
  WHO_BILLCYCLE,
  WHO_CUSTOMERS,
  type Entry,
  type Filter,
} from "@/features/activity/api";
import ActivityList from "@/features/activity/components/ActivityList.vue";
import EntryPanel from "@/features/activity/components/EntryPanel.vue";
import { useEntryWords } from "@/features/activity/composables/useEntryWords";
import { csv, download } from "@/utils/csv";
import { localDay, localTime } from "@/utils/dates";
import { upperFirst } from "@/utils/words";

// Activity: who did what and when, staff, customers and BillCycle itself, the newest first, so that anybody asking why
// something changed can find out. The filters are Who, What (the area an entry is in) and When, and words found in who
// acted or in what an entry says. Who offers only those who have acted, and What only the areas with entries, so that
// no choice finds nothing.
//
// The filters are in the page's address (?who=sortiz&what=settings&when=last7&q=…), so that a filtered list can be
// sent as a link, and so can a customer's whole trail, which their page leads to (?customer=…&when=any) and which the
// line over the list names. When is the last 30 days unless it says otherwise, as the drawing has it, and "any" is any
// time, as Emails offers it. An entry opened beside the list is in the address too (?entry=), so that Back closes it.
//
// Export CSV gives every entry the filters choose, in the page's words, read a few hundred at a time.
const { t, te, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useEntryWords();

const LIMIT = 50;
// The most entries the server sends at once, which is how many an export asks for each time.
const EXPORT_PAGE = 500;

type When = "last7" | "last30" | "thisYear" | "any";
const WHENS: { id: When; words: string }[] = [
  { id: "last7", words: "activity.last7" },
  { id: "last30", words: "activity.last30" },
  { id: "thisYear", words: "activity.thisYear" },
  { id: "any", words: "activity.anyTime" },
];

const one = (value: LocationQuery[string] | undefined): string => (typeof value === "string" ? value : "");
const who = computed(() => one(route.query.who));
const what = computed(() => one(route.query.what));
const customer = computed(() => one(route.query.customer));
const q = computed(() => one(route.query.q));
const when = computed<When>(() => {
  const w = one(route.query.when);
  return w === "last7" || w === "thisYear" || w === "any" ? w : "last30";
});
const filtered = computed(() => !!(who.value || what.value || customer.value || q.value) || when.value !== "last30");

// choose puts filters in the address, leaving out each that is back to the page's own: a filter chosen takes the
// place of the address the list was at, so Back leaves the page rather than going through every choice.
function choose(changes: Record<string, string>): void {
  const query: LocationQuery = { ...route.query };
  for (const [key, value] of Object.entries(changes)) {
    if (value && !(key === "when" && value === "last30")) {
      query[key] = value;
    } else {
      delete query[key];
    }
  }
  void router.replace({ query });
}
const chosenWho = computed({ get: () => who.value, set: (value: string) => choose({ who: value }) });
const chosenWhat = computed({ get: () => what.value, set: (value: string) => choose({ what: value }) });
const chosenWhen = computed({ get: () => when.value, set: (value: string) => choose({ when: value }) });

// The words are searched for a moment after typing stops, rather than at every key; and typed again when the address
// changes them, as Clear and Back do.
const typed = ref(q.value);
let typing: ReturnType<typeof setTimeout> | undefined;
watch(typed, (now) => {
  clearTimeout(typing);
  typing = setTimeout(() => choose({ q: now.trim() }), 250);
});
watch(q, (now) => {
  if (now !== typed.value.trim()) {
    typed.value = now;
  }
});
onBeforeUnmount(() => clearTimeout(typing));

function since(w: When, now = new Date()): string | undefined {
  const day = 86_400_000;
  switch (w) {
    case "last7":
      return new Date(now.getTime() - 7 * day).toISOString();
    case "last30":
      return new Date(now.getTime() - 30 * day).toISOString();
    case "thisYear":
      return new Date(now.getFullYear(), 0, 1).toISOString();
    default:
      return undefined;
  }
}
const filter = (): Filter => ({
  who: who.value,
  area: what.value,
  customer: customer.value,
  q: q.value,
  since: since(when.value),
});

const offset = ref(0);
const list = useLoad(() => getActivity({ ...filter(), limit: LIMIT, offset: offset.value }));
const page = computed(() => list.data.value);
const choices = useLoad(() => getChoices());
onMounted(() => {
  void list.load();
  void choices.load();
});
// A new filter starts at the first page, which is read once, whether or not the page changed.
watch([who, what, customer, q, when], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

// A trail with nothing in it at all, rather than nothing the filters choose: nobody has done anything yet.
const empty = computed(() => {
  const c = choices.data.value;
  return !!c && c.people.length === 0 && !c.billcycle && !c.customers;
});

// whoName is who a Who value names: a member of staff by their name, as the filter offers them.
function whoName(value: string): string {
  if (value === WHO_BILLCYCLE) {
    return app.name;
  }
  if (value === WHO_CUSTOMERS) {
    return t("activity.customers");
  }
  return choices.data.value?.people.find((p) => p.username === value)?.name ?? value;
}

// What each filter offers, and what the address chose even when the trail no longer has it, so that the choice shows.
const whoOptions = computed(() => {
  const c = choices.data.value;
  const out = [{ value: "", label: t("activity.anyone") }];
  for (const p of c?.people ?? []) {
    out.push({ value: p.username, label: p.name });
  }
  if (c?.billcycle) {
    out.push({ value: WHO_BILLCYCLE, label: app.name });
  }
  if (c?.customers) {
    out.push({ value: WHO_CUSTOMERS, label: t("activity.customers") });
  }
  if (who.value && !out.some((o) => o.value === who.value)) {
    out.push({ value: who.value, label: whoName(who.value) });
  }
  return out;
});
const whatOptions = computed(() => {
  const areas: string[] = [...(choices.data.value?.areas ?? [])];
  if (what.value && !areas.includes(what.value)) {
    areas.push(what.value);
  }
  return [{ value: "", label: t("activity.everything") }, ...areas.map((a) => ({ value: a, label: words.area(a) }))];
});

// The customer the address names, as the entries about them name them now.
const customerName = computed(
  () => page.value?.items.find((e) => e.customer?.slug === customer.value)?.customer?.name ?? customer.value,
);

// The line over a filtered list: how many entries, and the filters in words. "4 entries by Sam Ortiz in the last 30
// days."
const matched = computed(() => {
  const p = page.value;
  if (!p || !filtered.value) {
    return "";
  }
  const parts: string[] = [];
  if (who.value) {
    parts.push(
      who.value === WHO_CUSTOMERS
        ? t("activity.matchedByCustomers")
        : t("activity.matchedBy", { who: whoName(who.value) }),
    );
  }
  // Customers as an area goes without saying beside a customer.
  if (what.value && te(`activity.matchedIn.${what.value}`) && !(what.value === "customers" && customer.value)) {
    parts.push(t(`activity.matchedIn.${what.value}`));
  }
  if (customer.value) {
    parts.push(t("activity.matchedAbout", { customer: customerName.value }));
  }
  if (q.value) {
    parts.push(t("activity.matchedWith", { q: q.value }));
  }
  if (when.value !== "any") {
    parts.push(t(`activity.matchedWhen.${when.value}`));
  }
  const n = new Intl.NumberFormat(locale.value).format(p.total);
  return t("activity.matched", { n, filters: parts.join(" ") }, p.total).trim();
});

// Every entry the filters choose, as a CSV in the page's words. An entry that comes in while the export reads moves
// the rest a place along, so one can be read twice: each is kept once.
const exporting = useAction(async () => {
  const chosen = filter();
  const all = new Map<number, Entry>();
  for (let at = 0, total = 1; at < total; at += EXPORT_PAGE) {
    const got = await getActivity({ ...chosen, limit: EXPORT_PAGE, offset: at });
    total = got.items.length > 0 ? got.total : 0;
    for (const e of got.items) {
      all.set(e.id, e);
    }
  }
  const rows = [
    ["day", "time", "who", "what", "detail", "area", "from"].map((column) => t(`activity.csv.${column}`)),
    ...[...all.values()].map((e) => [
      localDay(e.occurred_at),
      localTime(e.occurred_at),
      e.actor_name,
      upperFirst(words.what(e)),
      words.detail(e),
      words.area(e.area),
      words.from(e),
    ]),
  ];
  download(t("activity.csv.file", { day: localDay(new Date().toISOString()) }), csv(rows));
});

// The entry opened beside the list: the list's own copy when it has one, or read by itself, as it is when the address
// is opened afresh.
const opened = computed(() => {
  const id = Number(route.query.entry);
  return Number.isInteger(id) && id > 0 ? id : null;
});
const panelOpen = ref(false);
const record = useLoad(() => getEntry(opened.value!));
watch(
  opened,
  (id) => {
    panelOpen.value = id !== null;
    if (id !== null) {
      const listed = page.value?.items.find((e) => e.id === id) ?? null;
      record.data.value = listed;
      record.error.value = "";
      if (!listed) {
        void record.load();
      }
    }
  },
  { immediate: true },
);
// Closed by its own button, Escape or a click beside it, the panel leaves the address too.
function closed(): void {
  if (opened.value !== null) {
    const query = { ...route.query };
    delete query.entry;
    void router.replace({ query });
  }
}
</script>

<template>
  <PageHead :title="t('activity.title')" :sub="t('activity.sub')">
    <template #actions>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="exporting.busy.value"
        @click="exporting.run()"
      >
        <i class="bi bi-download" aria-hidden="true"></i>{{ t("activity.export") }}
      </button>
    </template>
  </PageHead>
  <div v-if="exporting.error.value" class="alert alert-danger" role="alert">{{ exporting.error.value }}</div>

  <div class="bc-filters mb-3" role="search" :aria-label="t('activity.filters')">
    <div class="bc-find">
      <div class="input-group">
        <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
        <input
          v-model="typed"
          type="search"
          class="form-control"
          :placeholder="t('activity.find')"
          :aria-label="t('activity.find')"
        />
      </div>
    </div>
    <select v-model="chosenWho" class="form-select" :aria-label="t('activity.who')">
      <option v-for="o in whoOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
    </select>
    <select v-model="chosenWhat" class="form-select" :aria-label="t('activity.what')">
      <option v-for="o in whatOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
    </select>
    <select v-model="chosenWhen" class="form-select" :aria-label="t('activity.when')">
      <option v-for="w in WHENS" :key="w.id" :value="w.id">{{ t(w.words) }}</option>
    </select>
    <RouterLink v-if="filtered" :to="{ query: {} }" class="btn btn-sm btn-link" replace>{{
      t("activity.clear")
    }}</RouterLink>
  </div>

  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>
  <p v-if="matched" class="small text-body-secondary mb-2" aria-live="polite">{{ matched }}</p>
  <div v-if="page" class="card">
    <EmptyState v-if="empty" :title="t('activity.none')">{{ t("activity.noneMore") }}</EmptyState>
    <p v-else-if="page.items.length === 0" class="text-center text-body-secondary py-4 mb-0">
      {{ t("activity.noMatch") }}
    </p>
    <template v-else>
      <ActivityList :entries="page.items" />
      <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
    </template>
  </div>

  <BasePanel v-model:open="panelOpen" @closed="closed">
    <template #title>{{
      record.data.value ? upperFirst(words.what(record.data.value)) : t("activity.panel.entry")
    }}</template>
    <div v-if="record.error.value" class="alert alert-danger" role="alert">{{ record.error.value }}</div>
    <EntryPanel v-else-if="record.data.value" :entry="record.data.value" />
  </BasePanel>
</template>
