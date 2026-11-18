<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import {
  getCustomers,
  type AutopayFilter,
  type Owed,
  type PortalStanding,
  type Sort,
  type Tab,
} from "@/features/customers/api";
import CustomerTable from "@/features/customers/components/CustomerTable.vue";
import InviteAllModal from "@/features/customers/components/InviteAllModal.vue";
import { useCustomerCsv } from "@/features/customers/composables/useCustomerCsv";
import { useAdminSessionStore } from "@/stores/adminSession";
import { csv, download } from "@/utils/csv";
import { everyPage } from "@/utils/everyPage";
import { money } from "@/utils/money";

// Customers: everybody the business bills, each with what they owe, their subscription and their autopay. All is those
// on the lists, by name, by what they owe or the newest first, a page at a time. Owing is those of them who owe and
// Overdue those who are late, the most owed first, as they are for chasing it; Owing's foot adds up what its customers
// owe, every page of it. On autopay is those whose autopay charges their subscriptions' invoices. Archived is those
// taken off the lists, who keep everything and can be brought back. A search finds words in the name, the contact or
// the email; Autopay narrows them to those on autopay or not, and Portal to those whose contacts have visited the
// portal, were invited and have not, or neither. The tab, the search, the filters and the order are in the address
// (?status=owing&q=dental&autopay=on&portal=invited&sort=newest), the tab's own order left out, so that coming back from
// a customer finds the list as it was left. Under the title, how many there are; while anybody owes, how many owe and
// what, in each currency, the business's first; and while autopay charges anybody, how many.
//
// Export gives the list as it stands, its tab, search, filters and order, every page of it, as a CSV of the list's
// columns and each customer's main facts, read a few hundred at a time. Like New customer, it waits for the first.
//
// With the Portal filter at Never signed in, those who change customers can invite everyone on the list at once,
// which the drawing does not show: Invite them to the portal, beside Export, asks first with how many, and emails each
// one's billing contact a link to sign in. It is never offered on the Archived tab, whose customers cannot sign in,
// nor for a list of nobody.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = usePageToasts();

const LIMIT = 50;
const TABS: Tab[] = ["owing", "overdue", "autopay", "archived"];
const status = computed(() => TABS.find((x) => x === route.query.status));
const SORTS: Sort[] = ["name", "balance", "newest"];
// The tab's own order, which the address leaves out.
const usual = computed<Sort>(() => (status.value === "owing" || status.value === "overdue" ? "balance" : "name"));
const sort = computed<Sort>(() => SORTS.find((x) => x === route.query.sort) ?? usual.value);
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const STANDINGS: PortalStanding[] = ["visited", "invited", "never"];
const portal = computed(() => STANDINGS.find((p) => p === route.query.portal));
const AUTOPAYS: AutopayFilter[] = ["on", "off"];
const autopay = computed(() => AUTOPAYS.find((a) => a === route.query.autopay));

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

// An order chosen goes into the address, unless it is the tab's own.
function sortBy(chosen: string): void {
  changeQuery({ sort: chosen === usual.value ? undefined : chosen });
}

const offset = ref(0);
const list = useLoad(() =>
  getCustomers({
    status: status.value,
    q: searched.value,
    portal: portal.value,
    autopay: autopay.value,
    sort: sort.value === usual.value ? undefined : sort.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new tab, search or order starts at the first page, which is read once, whether or not the page changed.
watch([status, searched, portal, autopay, sort], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const amounts = (owed: Owed[]): string => owed.map((o) => money(o.total, o.currency, locale.value)).join(" + ");
const sub = computed(() => {
  const counts = page.value?.counts;
  if (!counts?.all) {
    return "";
  }
  const said = [t("customers.count", { n: count(counts.all) }, counts.all)];
  if (counts.owing > 0) {
    said.push(t("customers.owe", { n: count(counts.owing), amount: amounts(page.value!.owed.all) }, counts.owing));
  }
  if (counts.autopay > 0) {
    said.push(t("customers.onAutopay", { n: count(counts.autopay) }));
  }
  return said.join(" · ");
});
// The list as it stands, every page of it, as a CSV. A customer added while it reads moves the rest a place along, so one
// can be read twice: each is kept once.
const files = useCustomerCsv();
const exporting = useAction(async () => {
  const listed = await everyPage(
    (limit, at) =>
      getCustomers({
        status: status.value,
        q: searched.value,
        portal: portal.value,
        autopay: autopay.value,
        sort: sort.value === usual.value ? undefined : sort.value,
        limit,
        offset: at,
      }),
    (c) => c.slug,
  );
  download(files.file(), csv(files.rows(listed)));
});

// Invite them to the portal: the list's tab, search and filters, which the server reads the list by again, and the
// window that asks first.
const inviting = ref(false);
const listing = computed(() => ({
  status: status.value,
  q: searched.value,
  portal: portal.value,
  autopay: autopay.value,
}));
const invitable = computed(
  () =>
    portal.value === "never" &&
    status.value !== "archived" &&
    session.can("customers.edit") &&
    (page.value?.total ?? 0) > 0,
);
function invited(n: number): void {
  toasts.success(t("customers.inviteAll.sent", { n: count(n) }, n));
  void list.load();
}

// With nobody added yet, and no search, the page says how to begin rather than show an empty list: New customer, and
// for those who may import (Admins) the import from another system beside it, which the sentence offers only to them.
const importer = computed(() => session.can("settings.server"));
const nobody = computed(() => page.value !== null && page.value.counts.all + page.value.counts.archived === 0);

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  return [
    { id: undefined, label: t("customers.all"), count: counts?.all, query: keep },
    { id: "owing", label: t("customers.owing"), count: counts?.owing, query: { ...keep, status: "owing" } },
    { id: "overdue", label: t("customers.overdue"), count: counts?.overdue, query: { ...keep, status: "overdue" } },
    { id: "autopay", label: t("customers.autopayTab"), count: counts?.autopay, query: { ...keep, status: "autopay" } },
    { id: "archived", label: t("customers.archived"), count: counts?.archived, query: { ...keep, status: "archived" } },
  ];
});

// Narrowed by a filter, an empty list says to try other filters, as the invoices' does, since the search alone did not
// empty it.
const empty = computed(() => {
  if (portal.value || autopay.value) {
    return t("customers.noFilterMatch");
  }
  if (searched.value) {
    return t("customers.noMatch", { q: searched.value });
  }
  const none = {
    owing: "customers.noOwing",
    overdue: "customers.noOverdue",
    autopay: "customers.noAutopay",
    archived: "customers.noArchived",
  };
  return status.value ? t(none[status.value]) : "";
});
const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  const all = status.value ? p.counts[status.value] : p.counts.all;
  return t("customers.matched", { n: count(p.total), total: count(all), q: searched.value }, p.total);
});
// The drawing's total row is the Owing tab's.
const foot = computed(() => {
  const p = page.value;
  return p && status.value === "owing" ? { count: p.total, owed: p.owed.listed } : null;
});
</script>

<template>
  <PageHead :title="t('customers.title')" :sub="nobody ? '' : sub">
    <template v-if="!nobody" #actions>
      <button
        v-if="invitable"
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="inviting = true"
      >
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("customers.inviteAll.button") }}
      </button>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="exporting.busy.value"
        @click="exporting.run()"
      >
        <i class="bi bi-download" aria-hidden="true"></i>{{ t("customers.export") }}
      </button>
      <RouterLink
        v-if="session.can('customers.edit')"
        :to="{ name: 'admin-customer-new' }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>
  <div v-if="exporting.error.value" class="alert alert-danger" role="alert">{{ exporting.error.value }}</div>
  <InviteAllModal
    v-if="session.can('customers.edit')"
    v-model:open="inviting"
    :listing="listing"
    :count="page?.total ?? 0"
    @done="invited"
    @changed="list.load()"
  />

  <div v-if="nobody" class="card">
    <div class="card-body">
      <EmptyState :title="t('customers.none')">
        {{ importer ? t("customers.noneImport") : t("customers.noneMore") }}
        <template v-if="session.can('customers.edit') || importer" #actions>
          <RouterLink
            v-if="session.can('customers.edit')"
            :to="{ name: 'admin-customer-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.new") }}
          </RouterLink>
          <RouterLink v-if="importer" :to="{ name: 'admin-settings-data-import' }" class="btn btn-outline-secondary">
            {{ t("customers.importElsewhere") }}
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
        :value="autopay ?? ''"
        class="form-select"
        :aria-label="t('customers.autopayColumn')"
        @change="changeQuery({ autopay: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("customers.autopayAny") }}</option>
        <option value="on">{{ t("customers.autopayOn") }}</option>
        <option value="off">{{ t("customers.autopayOff") }}</option>
      </select>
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
        @change="sortBy(($event.target as HTMLSelectElement).value)"
      >
        <option value="name">{{ t("customers.byName") }}</option>
        <option value="balance">{{ t("customers.byBalance") }}</option>
        <option value="newest">{{ t("customers.newest") }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <CustomerTable :customers="page.items" :empty="empty" :foot="foot" />
      <BasePager
        v-if="page.total > LIMIT || !matched"
        v-model:offset="offset"
        :total="page.total"
        :limit="LIMIT"
        what="customers"
      />
      <div v-else class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
