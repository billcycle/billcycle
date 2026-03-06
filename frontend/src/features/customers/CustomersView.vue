<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { getCustomers, type PortalStanding, type Sort } from "@/features/customers/api";
import CustomerTable from "@/features/customers/components/CustomerTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// Customers: everybody the business bills. All is those on the lists, by name or the newest first, a page at a time;
// Archived is those taken off them, who keep everything and can be brought back. A search finds words in the name, the
// contact or the email, and Portal narrows them to those whose contacts have visited the portal, were invited and have
// not, or neither. The tab, the search, the filter and the order are in the address
// (?status=archived&q=dental&portal=invited&sort=newest), so that coming back from a customer finds the list as it was
// left.
//
// The drawing's Owing and Overdue tabs, the balance and the sort by it come with the home page; autopay and
// subscriptions with theirs; Export with the export.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();

const LIMIT = 50;
const archived = computed(() => route.query.status === "archived");
const sort = computed<Sort>(() => (route.query.sort === "newest" ? "newest" : "name"));
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const STANDINGS: PortalStanding[] = ["visited", "invited", "never"];
const portal = computed(() => STANDINGS.find((p) => p === route.query.portal));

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
  getCustomers({
    status: archived.value ? "archived" : undefined,
    q: searched.value,
    portal: portal.value,
    sort: sort.value === "newest" ? "newest" : undefined,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new tab, search or order starts at the first page, which is read once, whether or not the page changed.
watch([archived, searched, portal, sort], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const sub = computed(() => {
  const all = page.value?.counts.all;
  return all ? t("customers.count", { n: count(all) }, all) : "";
});
// With nobody added yet, and no search, the page says how to begin rather than show an empty list.
const nobody = computed(() => page.value !== null && page.value.counts.all + page.value.counts.archived === 0);

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  return [
    { id: false, label: t("customers.all"), count: counts?.all, query: keep },
    { id: true, label: t("customers.archived"), count: counts?.archived, query: { ...keep, status: "archived" } },
  ];
});

// Narrowed by the portal, an empty list says to try other filters, as the invoices' does, since the search alone did not
// empty it.
const empty = computed(() => {
  if (portal.value) {
    return t("customers.noFilterMatch");
  }
  return searched.value
    ? t("customers.noMatch", { q: searched.value })
    : archived.value
      ? t("customers.noArchived")
      : "";
});
const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  const all = archived.value ? p.counts.archived : p.counts.all;
  return t("customers.matched", { n: count(p.total), total: count(all), q: searched.value }, p.total);
});
</script>

<template>
  <PageHead :title="t('customers.title')" :sub="nobody ? '' : sub">
    <template v-if="session.can('customers.edit') && !nobody" #actions>
      <RouterLink :to="{ name: 'admin-customer-new' }" class="btn btn-primary d-inline-flex align-items-center gap-2">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div v-if="nobody" class="card">
    <div class="card-body">
      <EmptyState :title="t('customers.none')">
        {{ t("customers.noneMore") }}
        <template v-if="session.can('customers.edit')" #actions>
          <RouterLink
            :to="{ name: 'admin-customer-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.new") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else>
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('customers.tabs')">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.label"
          :to="{ query: tab.query }"
          class="nav-link"
          :class="{ active: tab.id === archived }"
          :aria-current="tab.id === archived ? 'page' : undefined"
        >
          {{ tab.label }}
          <span v-if="tab.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
            count(tab.count)
          }}</span>
        </RouterLink>
      </nav>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="words"
            type="search"
            class="form-control"
            :placeholder="t('customers.find')"
            :aria-label="t('customers.find')"
          />
        </div>
      </div>
      <select
        :value="portal ?? ''"
        class="form-select"
        :aria-label="t('customers.portal.column')"
        @change="changeQuery({ portal: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("customers.portal.any") }}</option>
        <option value="visited">{{ t("customers.portal.filterVisited") }}</option>
        <option value="invited">{{ t("customers.portal.filterInvited") }}</option>
        <option value="never">{{ t("customers.portal.filterNever") }}</option>
      </select>
      <select
        :value="sort"
        class="form-select"
        :aria-label="t('customers.sort')"
        @change="changeQuery({ sort: ($event.target as HTMLSelectElement).value === 'newest' ? 'newest' : undefined })"
      >
        <option value="name">{{ t("customers.byName") }}</option>
        <option value="newest">{{ t("customers.newest") }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <CustomerTable :customers="page.items" :empty="empty" />
      <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      <div v-else-if="matched" class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
