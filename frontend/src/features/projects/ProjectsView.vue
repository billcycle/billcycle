<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import { getProjects, statuses, type Opened, type Status, type Sum } from "@/features/projects/api";
import ProjectModal from "@/features/projects/components/ProjectModal.vue";
import ProjectTable from "@/features/projects/components/ProjectTable.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// Projects: every project, those under way first, each by the day it is due, the soonest first and those with no day
// after, a page at a time. All is every one; Active and Done, those under way and those finished. A search finds words
// in a project's name or its customer's, Customer narrows it to one customer's, and Lead to those one member of staff
// leads, the filters offering only those with projects. Each tab's count is how many it would list with the same
// filters. The tab and the filters are in the address (?status=active&customer=kestrel-law&lead=3&q=move), so that
// coming back from a project finds the list as it was left.
//
// Over the list, the drawing's figures, whatever the filters: what the billable time of projects by the hour not on an
// invoice sent comes to, its hours, and how much of it is on a draft, which opens Reports' Time for the roles that read
// the records; what the milestones of fixed prices still have to invoice, and the next day one is, which opens its
// project, each in the business's currency with any other apart under it, never converted; the hours the team has
// logged this week, and how many of them are billable, which opens Time for the roles that log time; and how many
// projects are under way, and of those how many are the business's own. With no project yet, the page says what one
// is rather than show an empty list, and offers the import from another system to those who may import (Admins),
// whose sentence alone says that an import brings projects.
//
// New project opens the window over the list, at an address of its own (/projects/new), for the roles that manage
// projects; a project started opens its page. Time opens the team's week, for the roles that log time.
const { t, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const say = useProjectWords();

const LIMIT = 50;
const canManage = computed(() => session.can("projects.manage"));
const canImport = computed(() => session.can("settings.server"));
const canLog = computed(() => session.can("time.log"));
const status = computed<Status | "">(() =>
  statuses.includes(route.query.status as Status) ? (route.query.status as Status) : "",
);
const customer = computed(() => (typeof route.query.customer === "string" ? route.query.customer : ""));
const lead = computed(() => {
  const n = Number(route.query.lead);
  return Number.isInteger(n) && n > 0 ? n : 0;
});
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));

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
  getProjects({
    status: status.value || undefined,
    customer: customer.value || undefined,
    lead: lead.value || undefined,
    q: searched.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new tab or filter starts at the first page, which is read once, whether or not the page changed.
watch([status, customer, lead, searched], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);

// None at all, which the figures say whatever the filters.
const none = computed(() => page.value !== null && page.value.figures.all === 0);
const sub = computed(() => {
  const f = page.value?.figures;
  return f && !none.value ? t("projects.count", { n: count(f.all), active: count(f.active) }, f.all) : "";
});

const tiles = computed(() => {
  const f = page.value?.figures;
  if (!f) {
    return [];
  }
  // What is to invoice in the business's currency, nothing when none is, and each other currency apart under it.
  const home = f.to_invoice.find((s) => s.currency === f.currency)?.amount ?? 0;
  const others = (sums: Sum[]) =>
    sums.filter((s) => s.currency !== f.currency).map((s) => `+ ${money(s.amount, s.currency, locale.value)}`);
  // The time not invoiced, in the business's currency, and how much of it is on a draft: all of it, some, or none.
  const time = f.time.amounts.find((s) => s.currency === f.currency)?.amount ?? 0;
  const drafted = f.time.drafted.find((s) => s.currency === f.currency)?.amount ?? 0;
  const onDraft =
    drafted === 0
      ? t("projects.noneOnDraft")
      : drafted === time
        ? t("projects.allOnDraft")
        : t("projects.someOnDraft", { amount: money(drafted, f.currency, locale.value) });
  return [
    {
      label: t("projects.timeNotInvoiced"),
      value: money(time, f.currency, locale.value),
      sub: t("projects.timeSub", { hours: say.hours(f.time.minutes), drafted: onDraft }),
      icon: "stopwatch",
      to: session.can("records.read") ? { name: "admin-reports", params: { report: "time" } } : null,
      extra: others(f.time.amounts),
    },
    {
      label: t("projects.toInvoice"),
      value: money(home, f.currency, locale.value),
      sub: f.next ? t("projects.nextOn", { day: calendarDay(f.next.on) }) : t("projects.noneScheduled"),
      icon: "flag",
      to: f.next ? { name: "admin-project", params: { id: String(f.next.project_id) } } : null,
      extra: others(f.to_invoice),
    },
    {
      label: t("projects.loggedThisWeek"),
      value: say.hours(f.week_minutes),
      sub: t("projects.weekBillable", {
        billable: say.hours(f.week_billable),
        pct: f.week_minutes ? Math.round((f.week_billable / f.week_minutes) * 100) : 0,
      }),
      icon: "calendar-week",
      to: canLog.value ? { name: "admin-time" } : null,
    },
    {
      label: t("projects.activeProjects"),
      value: count(f.active),
      sub: t("projects.internalCount", { n: count(f.internal) }),
      icon: "kanban",
    },
  ];
});

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  return [
    { id: "", label: t("projects.all"), count: counts?.all, query: keep },
    ...statuses.map((s) => ({
      id: s,
      label: t(`projects.statuses.${s}`),
      count: counts?.[s],
      query: { ...keep, status: s },
    })),
  ];
});

// A customer or a lead in the address that the filters no longer offer, as after the last of their projects is
// moved, is offered all the same, by what the address says, so that the select says what the list is of.
const customers = computed(() => {
  const offered = page.value?.filters.customers ?? [];
  return customer.value && !offered.some((c) => c.slug === customer.value)
    ? [...offered, { slug: customer.value, name: customer.value }]
    : offered;
});
const leads = computed(() => {
  const offered = page.value?.filters.leads ?? [];
  return lead.value && !offered.some((m) => m.id === lead.value)
    ? [...offered, { id: lead.value, name: String(lead.value) }]
    : offered;
});
const empty = computed(() => (searched.value ? t("projects.noMatch", { q: searched.value }) : t("projects.noneHere")));

// ---- the window
const adding = computed(() => route.name === "admin-project-new");
const windowOpen = ref(adding.value);
watch(adding, (now) => (windowOpen.value = now));

// The window closed by the person (its Cancel, its close button, Escape, or a click beside it) goes back to the list's
// address, which is where every way of closing it ends.
function closed(open: boolean): void {
  if (!open) {
    windowOpen.value = false;
    if (route.name === "admin-project-new") {
      void router.push({ name: "admin-projects", query: route.query });
    }
  }
}

// The tab names the new project while the window is open; the bar behind it still says Projects, as the drawing's
// does.
usePageTitle(() => (adding.value ? t("projects.new") : ""));
usePageCrumb(() => t("projects.title"));

function added(p: Opened): void {
  toasts.success(t("projects.added", { name: p.name }));
  void router.push({ name: "admin-project", params: { id: String(p.id) } });
}
</script>

<template>
  <PageHead :title="t('projects.title')" :sub="sub">
    <template v-if="(canManage || canLog) && !none" #actions>
      <RouterLink
        v-if="canLog"
        :to="{ name: 'admin-time' }"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-stopwatch" aria-hidden="true"></i>{{ t("projects.time") }}
      </RouterLink>
      <RouterLink
        v-if="canManage"
        :to="{ name: 'admin-project-new', query: route.query }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("projects.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div v-if="none" class="card">
    <div class="card-body">
      <EmptyState :title="t('projects.none')">
        {{ canImport ? t("projects.noneImport") : t("projects.noneMore") }}
        <template v-if="canManage || canImport" #actions>
          <RouterLink
            v-if="canManage"
            :to="{ name: 'admin-project-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("projects.new") }}
          </RouterLink>
          <RouterLink v-if="canImport" :to="{ name: 'admin-settings-data-import' }" class="btn btn-outline-secondary">
            {{ t("projects.importElsewhere") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else-if="page">
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('projects.tabs')">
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
    <div class="bc-kpis bc-work-kpis">
      <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
    </div>
    <div class="mt-4">
      <div class="bc-filters mb-3">
        <div class="bc-find">
          <div class="input-group">
            <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
            <input
              v-model="words"
              type="search"
              class="form-control"
              :placeholder="t('projects.find')"
              :aria-label="t('projects.find')"
            />
          </div>
        </div>
        <select
          :value="customer"
          class="form-select"
          :aria-label="t('projects.customer')"
          @change="changeQuery({ customer: ($event.target as HTMLSelectElement).value || undefined })"
        >
          <option value="">{{ t("projects.allCustomers") }}</option>
          <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
        </select>
        <select
          :value="lead ? String(lead) : ''"
          class="form-select"
          :aria-label="t('projects.lead')"
          @change="changeQuery({ lead: ($event.target as HTMLSelectElement).value || undefined })"
        >
          <option value="">{{ t("projects.anyoneLeading") }}</option>
          <option v-for="m in leads" :key="m.id" :value="String(m.id)">{{ m.name }}</option>
        </select>
      </div>
      <div class="card">
        <ProjectTable :projects="page.items" :empty="empty" />
        <BasePager v-model:offset="offset" :total="page.total" :limit="LIMIT" what="projects" />
      </div>
    </div>
  </template>

  <ProjectModal v-if="canManage" :open="windowOpen" :project="null" @saved="added" @update:open="closed" />
</template>
