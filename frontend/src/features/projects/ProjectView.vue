<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import CustomFieldList from "@/components/CustomFieldList.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { getCustomFields } from "@/features/custom-fields/api";
import {
  changeTask,
  getProject,
  invoiceMilestone,
  invoiceTime,
  type Logged,
  type Milestone,
  type Opened,
  type ProjectInvoice,
  type Task,
  type TimeChosen,
} from "@/features/projects/api";
import HoursUsed from "@/features/projects/components/HoursUsed.vue";
import InvoiceTimeModal from "@/features/projects/components/InvoiceTimeModal.vue";
import OverdueNotice from "@/features/projects/components/OverdueNotice.vue";
import ProjectModal from "@/features/projects/components/ProjectModal.vue";
import TaskModal from "@/features/projects/components/TaskModal.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, dayAndYear, fromToday, shortWeekday } from "@/utils/dates";

// One project, as drawn for each way of billing one. The head says who it is for, how it is billed and who leads it,
// with where it stands beside its name; an internal project says it is the business's own, and a notice says its time
// is never invoiced.
//
// A project by the hour's figures are the hours logged of its budget, or the hours alone with none, and the day it is
// due, with how far off it is; its Time card lists all the time logged on it, the latest first, each with the day,
// whose it is, its task and note, its hours and that it is not invoiced yet, with their total under them. A fixed
// price's figures are its price, the hours logged of its budget, what is still to invoice of it, in how many milestones
// and the next day one is invoiced on, and what the price comes to an hour of the time logged so far, and would if it
// took all of its budget. Its Milestones card lists each, with its amount, the day it is invoiced on or what it waits
// for, and whether it is scheduled or waits, with their total under them; its Time card lists this week's time, in the
// price, and its Budget card the hours used of the budget, logged and left. An internal project's figures are the
// hours logged on it, this week's under them, whoever logged them, and the day it is due; its Time card lists this
// week's time, not billable, and its Tasks card each task's hours this week, then the hours before it.
//
// The Tasks card lists what there is to do, ticked off as it is done, with how many are and the hours logged on each,
// and the time on no task; Details has the rest, and what the project holds in the business's own fields on projects,
// under Custom fields, as a customer's Details card has theirs. A fixed price's time is logged against its milestones,
// so its Tasks card is shown only once it has tasks.
//
// For the roles that manage projects, Edit project, and Details' Edit, open the project's window, where it is marked
// done or reopened too; the Tasks card's Add opens a task's window, a task's name opens it to rename or remove it, and
// the mark beside the name ticks it off, or not. For the roles that log time, Log time, in the head and on the Time
// card, opens Time's Add time with the project chosen, while it is under way: a project marked done takes no new time.
//
// Invoicing, for the roles that invoice time. A project by the hour's figures say what of its billable time is not
// invoiced yet, at its rate, or once all of that is on a draft, what the draft comes to, which the tile opens; and what
// its invoices sent have billed. Each entry says whether it is not invoiced, on a draft, billed or paid. Invoice
// unbilled time, while some of its time is on no invoice, opens the window that puts the time chosen on a new draft,
// which the page then opens; /projects/{id}?invoice=1, as Time's Ready to invoice and a customer's Projects tab lead
// here, opens it at once. While time is on a draft, a notice over the figures says so, with Open the draft; the
// Invoices card lists the invoices billing the project's work, drafts first. A fixed price's Price says how much of it
// is invoiced; each milestone says whether it is scheduled, waits, is on a draft, billed or paid, and Invoice now
// drafts one not on an invoice yet, as Invoice a milestone does the first of them, each then opening the draft. What
// the customer owes past due is said over the figures of a project billed either way, with Open, which leads to the
// invoice longest overdue.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const words = useProjectWords();

const id = computed(() => Number(route.params.id));
const project = ref<Opened | null>(null);
// The business's own fields on projects, for Details: read once, as every project has the same.
const customFields = useLoad(() => getCustomFields());
const ownFields = computed(() => (customFields.data.value ?? []).filter((f) => f.on === "project"));
void customFields.load();
const loadError = ref("");
const actError = ref("");
const canManage = computed(() => session.can("projects.manage"));
const canInvoice = computed(() => session.can("time.invoice"));

const heading = computed(() => project.value?.name ?? "");
usePageTitle(heading);
usePageCrumb(heading);

watch(
  id,
  async (now) => {
    project.value = null;
    loadError.value = "";
    actError.value = "";
    try {
      const p = await getProject(now);
      if (id.value === now) {
        project.value = p;
      }
    } catch (e) {
      // What became of one whose address has been left is not said of the one here now.
      if (id.value !== now) {
        return;
      }
      if (!isRefusal(e, "not_found")) {
        loadError.value = errorMessage(e);
        return;
      }
      // A project nobody has is the not-found page, at the address asked for.
      await router.replace({
        name: "admin-not-found",
        params: { pathMatch: route.path.slice(1).split("/") },
        query: route.query,
        hash: route.hash,
      });
    }
  },
  { immediate: true },
);

const internal = computed(() => project.value?.billing === "internal");
const fixed = computed(() => project.value?.billing === "fixed");
const hourly = computed(() => project.value?.billing === "hourly");
// Log time is for the roles that log time, on a project still under way.
const canLog = computed(() => session.can("time.log") && project.value?.status === "active");
const logTime = computed(() => ({
  name: "admin-time",
  query: { add: "1", project: String(project.value?.id ?? "") },
}));

const minutesOf = (list: Logged[]): number => list.reduce((n, e) => n + e.minutes, 0);
// This week's time on it, where the business is, which a fixed price's and an internal project's Time card list.
const thisWeek = computed(() => {
  const p = project.value;
  return p ? p.entries.filter((e) => e.worked_on >= p.week_start && e.worked_on <= p.week_end) : [];
});
const weekMinutes = computed(() => minutesOf(thisWeek.value));
// The time the Time card lists: a project by the hour's, all of it, as it is invoiced from there; the others', this
// week's.
const listed = computed(() => (hourly.value ? (project.value?.entries ?? []) : thisWeek.value));

const tiles = computed(() => {
  const p = project.value;
  if (!p) {
    return [];
  }
  const due = p.due_on
    ? [
        {
          label: t("projects.page.due"),
          value: calendarDay(p.due_on),
          sub: fromToday(p.due_on, p.today),
          icon: "calendar-event",
        },
      ]
    : [];
  // A budget of no hours is no budget, as the list has it.
  const used = p.budget_minutes
    ? {
        label: t("projects.page.hours"),
        value: t("projects.hoursOf", { logged: words.qty(p.logged_minutes), budget: words.hours(p.budget_minutes) }),
        sub: t("projects.page.ofBudget", { pct: Math.round((p.logged_minutes / p.budget_minutes) * 100) }),
        icon: "stopwatch",
      }
    : {
        label: t("projects.page.hours"),
        value: words.hours(p.logged_minutes),
        sub: t("projects.noBudget"),
        icon: "stopwatch",
      };
  if (internal.value) {
    // Whoever has logged time on it, the latest first.
    const people = [...new Set(p.entries.map((e) => e.person.name))];
    return [
      {
        label: t("projects.page.logged"),
        value: words.hours(p.logged_minutes),
        sub: t("projects.page.thisWeek", { hours: words.hours(weekMinutes.value) }),
        icon: "stopwatch",
      },
      { label: t("projects.page.people"), value: String(people.length), sub: people.join(", "), icon: "people" },
      ...due,
    ];
  }
  if (!fixed.value) {
    return [used, waiting(p), invoiced(p), ...due];
  }
  // The next day a milestone still to invoice is invoiced on, the soonest from today on, as the list's figure
  // counts it: a day gone is no longer next, though its milestone is still to invoice.
  const next = p.milestones
    .map((m) => m.due_on)
    .filter((on) => on !== "" && on >= p.today)
    .sort()[0];
  const n = p.milestones_left;
  // What the price comes to an hour, in its currency's smallest unit: nothing yet with no time logged.
  const perHour = (minutes: number): string => words.amount(Math.round((p.price * 60) / minutes), p.currency);
  // What of the price is on an invoice sent.
  const billed = p.price - p.to_invoice;
  return [
    {
      label: t("projects.page.price"),
      value: words.amount(p.price, p.currency),
      sub: t("projects.page.priceInvoiced", {
        amount: words.amount(billed, p.currency),
        pct: p.price ? Math.round((billed / p.price) * 100) : 0,
      }),
      icon: "tag",
    },
    used,
    {
      label: t("projects.page.stillToInvoice"),
      value: words.amount(p.to_invoice, p.currency),
      sub: next
        ? t("projects.page.leftNext", { n, day: calendarDay(next) }, n)
        : t("projects.milestonesLeft", { n }, n),
      icon: "flag",
    },
    {
      label: t("projects.page.perHour"),
      value: p.logged_minutes ? perHour(p.logged_minutes) : "—",
      sub: p.budget_minutes
        ? t("projects.page.perHourAll", { rate: perHour(p.budget_minutes), budget: words.hours(p.budget_minutes) })
        : "",
      icon: "calculator",
    },
  ];
});

// waiting is what a project by the hour's billable time not on an invoice sent comes to: what of it is on no invoice,
// at its rate, as amber while there is some; or once all of it is on a draft, what the draft comes to, which the tile
// opens, or the drafts, the newest of them.
function waiting(p: Opened) {
  const time = p.time!;
  const rate = words.amount(p.rate, p.currency);
  if (time.free_minutes === 0 && time.drafted_minutes > 0) {
    const draft = drafts.value[0];
    return {
      label: t("projects.page.onDraft"),
      value: words.amount(time.drafted_amount, p.currency),
      sub: t("projects.page.hoursAt", { hours: words.hours(time.drafted_minutes), rate }),
      icon: "receipt",
      to: draft ? { name: "admin-invoice-draft", params: { id: String(draft.id) } } : null,
    };
  }
  return {
    label: t("projects.page.notInvoiced"),
    value: words.amount(time.free_amount, p.currency),
    sub: t("projects.page.hoursAt", { hours: words.hours(time.free_minutes), rate }),
    icon: "hourglass-split",
    tone: time.free_minutes > 0 ? ("warn" as const) : ("" as const),
  };
}

// invoiced is what a project by the hour's invoices sent have billed for its time, and on how many.
function invoiced(p: Opened) {
  const time = p.time!;
  const n = p.invoices.filter((i) => i.status !== "draft" && i.minutes > 0).length;
  return {
    label: t("projects.page.invoiced"),
    value: words.amount(time.invoiced_amount, p.currency),
    sub:
      time.invoiced_minutes > 0
        ? t("projects.page.invoicedOn", { hours: words.hours(time.invoiced_minutes), n }, n)
        : t("projects.page.nothingSent"),
    icon: "send",
  };
}

// The drafts billing the project's work, the newest first, as the Invoices card lists them.
const drafts = computed(() => project.value?.invoices.filter((i) => i.status === "draft") ?? []);

// The notice over a project by the hour's figures while its time is on a draft: all of it, as drawn, or what of it is,
// on the draft or the drafts, and what they come to.
const draftNotice = computed(() => {
  const p = project.value;
  const time = p?.time;
  if (!p || !time || time.drafted_minutes === 0 || drafts.value.length === 0) {
    return null;
  }
  const hours = words.hours(time.drafted_minutes);
  const amount = words.amount(time.drafted_amount, p.currency);
  const n = drafts.value.length;
  const lead =
    time.drafted_minutes === p.logged_minutes
      ? t("projects.page.allOnDraft", { hours }, n)
      : t("projects.page.someOnDraft", { hours }, n);
  const more =
    n === 1
      ? t("projects.page.draftFor", { amount, day: calendarDay(drafts.value[0]!.issued_on) })
      : t("projects.page.draftsFor", { amount, n });
  return { lead, more, draft: drafts.value[0]! };
});

// Invoice unbilled time is for the roles that invoice time, while some of a project by the hour's billable time is on
// no invoice.
const canInvoiceTime = computed(() => canInvoice.value && hourly.value && (project.value?.time?.free_minutes ?? 0) > 0);

// The milestones not on an invoice yet, which Invoice now drafts, and Invoice a milestone the first of.
const notInvoiced = (m: Milestone): boolean => m.status === "scheduled" || m.status === "pending";
const nextToInvoice = computed(() => project.value?.milestones.find(notInvoiced) ?? null);

// What the Time card says under its title: of a project by the hour's time, how much is billable, at its rate; of a
// fixed price's, this week's and all of it, kept against the budget; of an internal project's, this week's and what
// came before it.
const timeSub = computed(() => {
  const p = project.value;
  if (!p) {
    return "";
  }
  const week = words.hours(weekMinutes.value);
  if (fixed.value) {
    return t("projects.page.timeWeekFixed", { week, all: words.hours(p.logged_minutes) });
  }
  if (internal.value) {
    return t("projects.page.timeWeekInternal", {
      week,
      before: words.hours(Math.max(0, p.logged_minutes - weekMinutes.value)),
    });
  }
  const n = p.entries.length;
  if (n === 0) {
    return "";
  }
  const billable = p.entries.filter((e) => e.billable).length;
  const rate = words.amount(p.rate, p.currency);
  if (billable === n) {
    return t("projects.page.timeAll", { n, rate }, n);
  }
  return billable === 0 ? t("projects.page.timeNone", { n }, n) : t("projects.page.timeSome", { n, billable, rate });
});

// The side column's cards, in the drawing's order: a project by the hour's tasks, invoices and details; an internal
// project's tasks and details; a fixed price's details and budget, with its tasks, which are not drawn, after them.
const side = computed(() =>
  fixed.value ? ["details", "budget", "tasks"] : hourly.value ? ["tasks", "invoices", "details"] : ["tasks", "details"],
);

// The task or milestone time is on, or none.
const partOf = (e: Logged): string => e.milestone?.name ?? e.task?.name ?? "";

const done = computed(() => project.value?.tasks.filter((task) => task.done).length ?? 0);
const showTasks = computed(() => project.value !== null && (!fixed.value || project.value.tasks.length > 0));
// The time the Tasks card counts against each task: an internal project's, this week's, as drawn; any other's, all of
// it. With it, the minutes on no task, a fixed price's on its milestones apart, and an internal project's before this
// week.
const counted = computed(() => (internal.value ? thisWeek.value : (project.value?.entries ?? [])));
const byTask = computed(() => {
  const out = new Map<number, number>();
  for (const e of counted.value) {
    if (e.task) {
      out.set(e.task.id, (out.get(e.task.id) ?? 0) + e.minutes);
    }
  }
  return out;
});
const noTask = computed(() => minutesOf(counted.value.filter((e) => !e.task && !e.milestone)));
const before = computed(() =>
  internal.value ? Math.max(0, (project.value?.logged_minutes ?? 0) - weekMinutes.value) : 0,
);

// An invoice billing the project's work, as the Invoices card says it: a draft has no number yet and opens in the
// editor, one sent its page; under it, when it was made, or sent, and the time it bills.
function invoiceName(i: ProjectInvoice): string {
  return i.number ?? t("projects.page.draftInvoice");
}
function invoiceSub(i: ProjectInvoice): string {
  const hours = i.minutes > 0 ? words.hours(i.minutes) : "";
  return [
    i.status === "draft"
      ? t("projects.page.noNumber", { day: calendarDay(i.issued_on) })
      : t("projects.page.issued", { day: calendarDay(i.issued_on) }),
    hours,
  ]
    .filter(Boolean)
    .join(" · ");
}
const invoiceTo = (i: ProjectInvoice) =>
  i.number
    ? { name: "admin-invoice", params: { number: i.number } }
    : { name: "admin-invoice-draft", params: { id: String(i.id) } };
// A sent invoice past its due day is overdue, as the invoices list says it.
const overdueNow = (i: ProjectInvoice): boolean =>
  i.status === "due" && i.due_on !== "" && i.due_on < (project.value?.today ?? "");

// ---- invoicing
// Invoice unbilled time's window, open at /projects/{id}?invoice=1, which closing it takes away.
const invoicing = computed({
  get: () => route.query.invoice === "1" && canInvoiceTime.value,
  set(on: boolean) {
    const query = { ...route.query };
    if (on) {
      query.invoice = "1";
    } else {
      delete query.invoice;
    }
    void router.replace({ query });
  },
});
// The draft made opens in the editor, the window closing as the page is left; not from another project's page, for
// somebody who has gone there since.
async function openDraft(project: number, draft: number): Promise<void> {
  if (id.value === project) {
    await router.push({ name: "admin-invoice-draft", params: { id: String(draft) } });
  }
}
async function sendTime(project: number, chosen: TimeChosen): Promise<void> {
  const made = await invoiceTime(project, chosen);
  toasts.success(t("projects.page.drafted"));
  await openDraft(project, made.id);
}
// refused says why something was, over the project it was asked of: not over another whose address has been gone to
// since.
function refused(project: number, e: unknown): void {
  if (id.value === project) {
    actError.value = errorMessage(e);
  }
}
// Invoice now and Invoice a milestone draft the milestone's invoice, which the editor then opens.
const drafting = ref(0);
async function draftMilestone(m: Milestone): Promise<void> {
  const p = project.value;
  if (!p || drafting.value) {
    return;
  }
  drafting.value = m.id;
  actError.value = "";
  try {
    const made = await invoiceMilestone(p.id, m.id);
    toasts.success(t("projects.page.milestoneDrafted", { name: m.name }));
    await openDraft(p.id, made.id);
  } catch (e) {
    refused(p.id, e);
  } finally {
    drafting.value = 0;
  }
}

// ---- the project's window
const editing = ref(false);
function saved(p: Opened): void {
  const was = project.value;
  project.value = p;
  editing.value = false;
  if (was && was.status !== p.status) {
    toasts.success(t(p.status === "done" ? "projects.page.doneToast" : "projects.page.reopened", { name: p.name }));
  } else {
    toasts.success(t("projects.page.saved", { name: p.name }));
  }
}

// ---- tasks
const taskOpen = ref(false);
const shownTask = ref<Task | null>(null);
function openTask(task: Task | null): void {
  shownTask.value = task;
  taskOpen.value = true;
}
function taskSaved(task: Task, added: boolean): void {
  const p = project.value;
  if (p) {
    p.tasks = added ? [...p.tasks, task] : p.tasks.map((x) => (x.id === task.id ? task : x));
  }
  taskOpen.value = false;
  toasts.success(t(added ? "projects.page.taskAdded" : "projects.page.taskSaved", { name: task.name }));
}
function taskRemoved(task: Task): void {
  const p = project.value;
  if (p) {
    p.tasks = p.tasks.filter((x) => x.id !== task.id);
  }
  taskOpen.value = false;
  toasts.success(t("projects.page.taskRemoved", { name: task.name }));
}

// A window left open belongs to the project whose address has been left: it would open again by itself over the next.
watch(id, () => {
  editing.value = false;
  taskOpen.value = false;
});

// Ticking a task off, or not, is kept at once; the mark shows what was kept.
const ticking = ref(0);
async function tick(task: Task): Promise<void> {
  const p = project.value;
  if (!p || ticking.value) {
    return;
  }
  ticking.value = task.id;
  actError.value = "";
  try {
    const got = await changeTask(p.id, task.id, { done: !task.done });
    p.tasks = p.tasks.map((x) => (x.id === got.id ? got : x));
  } catch (e) {
    refused(p.id, e);
  } finally {
    ticking.value = 0;
  }
}
</script>

<template>
  <PageHead :title="heading">
    <template #title>
      <span>{{ heading }}</span>
      <StatusBadge v-if="project" :tone="words.tone(project.status)">{{ words.status(project.status) }}</StatusBadge>
    </template>
    <template v-if="project" #sub>
      <template v-if="!project.customer">{{
        project.lead ? t("projects.page.internalSubLed", { lead: project.lead.name }) : t("projects.page.internalSub")
      }}</template>
      <I18nT v-else-if="project.lead" keypath="projects.page.subLed" scope="global">
        <template #customer>
          <RouterLink
            :to="{ name: 'admin-customer', params: { slug: project.customer.slug } }"
            class="fw-semibold link-body-emphasis"
            >{{ project.customer.name }}</RouterLink
          >
        </template>
        <template #billing>{{ words.billing(project) }}</template>
        <template #lead>{{ project.lead.name }}</template>
      </I18nT>
      <I18nT v-else keypath="projects.page.sub" scope="global">
        <template #customer>
          <RouterLink
            :to="{ name: 'admin-customer', params: { slug: project.customer.slug } }"
            class="fw-semibold link-body-emphasis"
            >{{ project.customer.name }}</RouterLink
          >
        </template>
        <template #billing>{{ words.billing(project) }}</template>
      </I18nT>
    </template>
    <template v-if="project && (canManage || canLog || canInvoiceTime || (canInvoice && fixed))" #actions>
      <button
        v-if="canManage"
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="editing = true"
      >
        <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("projects.page.edit") }}
      </button>
      <RouterLink
        v-if="canLog"
        :to="logTime"
        class="btn d-inline-flex align-items-center gap-2"
        :class="internal ? 'btn-primary' : 'btn-outline-secondary'"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("projects.page.logTime") }}
      </RouterLink>
      <button
        v-if="canInvoiceTime"
        type="button"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        @click="invoicing = true"
      >
        <i class="bi bi-receipt" aria-hidden="true"></i>{{ t("projects.page.invoiceTime") }}
      </button>
      <button
        v-if="canInvoice && fixed && nextToInvoice"
        type="button"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="drafting !== 0"
        @click="draftMilestone(nextToInvoice)"
      >
        <i class="bi bi-receipt" aria-hidden="true"></i>{{ t("projects.page.invoiceMilestone") }}
      </button>
    </template>
  </PageHead>
  <div v-if="loadError || actError" class="alert alert-danger" role="alert">{{ loadError || actError }}</div>

  <template v-if="project">
    <div v-if="internal" class="alert alert-secondary d-flex gap-2 align-items-start mb-3" role="note">
      <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("projects.page.internalLead") }}</b> {{ t("projects.page.internalMore") }}
      </div>
    </div>
    <OverdueNotice
      v-if="project.overdue && project.customer"
      :customer="project.customer.name"
      :overdue="project.overdue"
      :currency="project.currency"
      :of="fixed ? 'milestone' : 'time'"
      open
    />
    <div v-if="draftNotice" class="alert alert-info d-flex gap-2 align-items-start mb-3 bc-alert-acts" role="alert">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ draftNotice.lead }}</b> {{ draftNotice.more }}
      </div>
      <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <RouterLink
          :to="{ name: 'admin-invoice-draft', params: { id: String(draftNotice.draft.id) } }"
          class="btn btn-sm btn-primary"
          >{{ t("projects.page.openDraft") }}</RouterLink
        >
      </div>
    </div>
    <div v-if="tiles.length" class="bc-kpis bc-work-kpis" :class="{ 'bc-work-kpis-3': internal }">
      <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
    </div>

    <div class="row g-4 mt-0">
      <div class="col-xl-8 d-grid gap-4 align-content-start">
        <div v-if="fixed" class="card" data-test="milestones">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("projects.page.milestones") }}</h2>
              <p class="bc-sub">{{ t("projects.page.milestonesSub") }}</p>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("projects.page.milestone") }}</th>
                  <th scope="col" class="bc-money">{{ t("projects.page.amount") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("projects.page.when") }}</th>
                  <th scope="col">{{ t("projects.page.status") }}</th>
                  <th scope="col" class="text-end">
                    <span class="visually-hidden">{{ t("projects.page.act") }}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="m in project.milestones" :key="m.id">
                  <td>
                    <span class="fw-semibold">{{ m.name }}</span>
                  </td>
                  <td class="bc-money">{{ words.amount(m.amount, project.currency) }}</td>
                  <td class="d-none d-md-table-cell">
                    <span v-if="m.status === 'invoiced' || m.status === 'paid'" class="text-body-secondary">{{
                      t("projects.nothing")
                    }}</span>
                    <span v-else-if="m.due_on" class="bc-num text-nowrap">{{ calendarDay(m.due_on) }}</span>
                    <template v-else>{{ m.waits_for }}</template>
                  </td>
                  <td>
                    <StatusBadge v-if="m.status === 'pending'" status="pending">{{
                      t("projects.page.statuses.pending")
                    }}</StatusBadge>
                    <StatusBadge v-else-if="m.status === 'scheduled'" tone="accent">{{
                      t("projects.page.statuses.scheduled")
                    }}</StatusBadge>
                    <StatusBadge v-else-if="m.status === 'drafted'">{{
                      t("projects.page.statuses.drafted")
                    }}</StatusBadge>
                    <StatusBadge v-else-if="m.status === 'paid'" status="paid">{{
                      t("projects.page.statuses.paid")
                    }}</StatusBadge>
                    <StatusBadge v-else tone="ok">{{ t("projects.page.statuses.invoiced") }}</StatusBadge>
                  </td>
                  <td class="text-end">
                    <button
                      v-if="canInvoice && notInvoiced(m)"
                      type="button"
                      class="btn btn-sm btn-outline-secondary text-nowrap"
                      :disabled="drafting !== 0"
                      @click="draftMilestone(m)"
                    >
                      {{ t("projects.page.invoiceNow") }}
                    </button>
                  </td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ t("projects.page.total") }}</td>
                  <td class="bc-money">{{ words.amount(project.price, project.currency) }}</td>
                  <td class="d-none d-md-table-cell"></td>
                  <td></td>
                  <td></td>
                </tr>
              </tfoot>
            </table>
          </div>
        </div>

        <div class="card" data-test="time">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ hourly ? t("projects.page.time") : t("projects.page.timeWeek") }}</h2>
              <p v-if="timeSub" class="bc-sub">{{ timeSub }}</p>
            </div>
            <div v-if="canLog" class="bc-acts">
              <RouterLink :to="logTime" class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2">
                <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("projects.page.logTime") }}
              </RouterLink>
            </div>
          </div>
          <div v-if="listed.length" class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("projects.page.date") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("projects.page.who") }}</th>
                  <th scope="col">{{ t("projects.page.task") }}</th>
                  <th scope="col" class="bc-money">{{ t("projects.page.hours") }}</th>
                  <th scope="col" class="d-none d-sm-table-cell">{{ t("projects.page.billingColumn") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="e in listed" :key="e.id">
                  <td>
                    <span class="bc-num text-nowrap">{{ shortWeekday(e.worked_on) }}</span>
                  </td>
                  <td class="d-none d-md-table-cell">
                    <span class="d-inline-flex align-items-center gap-2"
                      ><StaffAvatar :name="e.person.name" /><span class="text-nowrap">{{ e.person.name }}</span></span
                    >
                  </td>
                  <td>
                    <span class="fw-semibold" :class="{ 'text-body-secondary': !partOf(e) }">{{
                      partOf(e) || t("projects.page.noTask")
                    }}</span><span v-if="e.note" class="bc-cell-sub">{{ e.note }}</span>
                  </td>
                  <td class="bc-money">{{ words.qty(e.minutes) }}</td>
                  <td class="d-none d-sm-table-cell">
                    <BaseChip v-if="fixed">{{ t("projects.page.inThePrice") }}</BaseChip>
                    <BaseChip v-else-if="internal || !e.billable">{{ t("projects.page.notBillable") }}</BaseChip>
                    <StatusBadge v-else-if="e.billed === 'draft'">{{ t("projects.page.onADraft") }}</StatusBadge>
                    <StatusBadge v-else-if="e.billed === 'due'" tone="ok">{{ t("projects.page.billed") }}</StatusBadge>
                    <StatusBadge v-else-if="e.billed === 'paid'" status="paid">{{
                      t("projects.page.statuses.paid")
                    }}</StatusBadge>
                    <StatusBadge v-else tone="warn">{{ t("projects.page.unbilled") }}</StatusBadge>
                  </td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ t("projects.page.total") }}</td>
                  <td class="d-none d-md-table-cell"></td>
                  <td></td>
                  <td class="bc-money">{{ words.qty(minutesOf(listed)) }}</td>
                  <td class="d-none d-sm-table-cell"></td>
                </tr>
              </tfoot>
            </table>
          </div>
          <div v-else class="card-body small text-body-secondary">
            {{ hourly ? t("projects.page.noTime") : t("projects.page.noTimeWeek") }}
          </div>
        </div>
      </div>

      <div class="col-xl-4 d-grid gap-4 align-content-start">
        <template v-for="part in side" :key="part">
          <template v-if="part === 'tasks'">
            <div v-if="showTasks" class="card" data-test="tasks">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("projects.page.tasks") }}</h2>
                  <p v-if="project.tasks.length" class="bc-sub">
                    {{
                      internal
                        ? t("projects.page.tasksWeek")
                        : t("projects.page.tasksDone", { done, n: project.tasks.length })
                    }}
                  </p>
                </div>
                <div v-if="canManage" class="bc-acts">
                  <button
                    type="button"
                    class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                    @click="openTask(null)"
                  >
                    <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("projects.page.add") }}
                  </button>
                </div>
              </div>
              <ul v-if="project.tasks.length" class="list-group list-group-flush">
                <li
                  v-for="task in project.tasks"
                  :key="task.id"
                  class="list-group-item d-flex align-items-center gap-2"
                >
                  <button
                    v-if="canManage"
                    type="button"
                    class="btn p-0 border-0 lh-1 flex-none"
                    :aria-pressed="task.done"
                    :aria-label="t('projects.page.doneMark', { name: task.name })"
                    :disabled="ticking === task.id"
                    @click="tick(task)"
                  >
                    <i
                      class="bi"
                      :class="task.done ? 'bi-check-circle-fill text-success' : 'bi-circle text-body-secondary'"
                      aria-hidden="true"
                    ></i>
                  </button>
                  <i
                    v-else
                    class="bi flex-none"
                    :class="task.done ? 'bi-check-circle-fill text-success' : 'bi-circle text-body-secondary'"
                    :aria-label="task.done ? t('projects.page.isDone') : t('projects.page.notDone')"
                    role="img"
                  ></i>
                  <button
                    v-if="canManage"
                    type="button"
                    class="btn btn-link p-0 border-0 text-start text-decoration-none flex-grow-1 min-w-0"
                    :class="task.done ? 'link-secondary' : 'link-body-emphasis'"
                    @click="openTask(task)"
                  >
                    {{ task.name }}
                  </button>
                  <span v-else class="flex-grow-1 min-w-0" :class="{ 'text-body-secondary': task.done }">{{
                    task.name
                  }}</span>
                  <span v-if="byTask.get(task.id)" class="bc-num small">{{ words.hours(byTask.get(task.id)!) }}</span>
                </li>
                <li
                  v-if="!fixed && noTask > 0"
                  class="list-group-item d-flex align-items-center gap-2"
                  data-test="no-task"
                >
                  <span class="flex-grow-1 min-w-0 text-body-secondary">{{ t("projects.page.noTask") }}</span>
                  <span class="bc-num small">{{ words.hours(noTask) }}</span>
                </li>
                <li v-if="before > 0" class="list-group-item d-flex align-items-center gap-2" data-test="before-week">
                  <span class="flex-grow-1 min-w-0 text-body-secondary">{{ t("projects.page.beforeWeek") }}</span>
                  <span class="bc-num small">{{ words.hours(before) }}</span>
                </li>
              </ul>
              <div v-else class="card-body small text-body-secondary">{{ t("projects.page.noTasks") }}</div>
            </div>
          </template>
          <div v-else-if="part === 'invoices'" class="card" data-test="invoices">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("projects.page.invoices") }}</h2>
              </div>
            </div>
            <ul v-if="project.invoices.length" class="list-group list-group-flush">
              <li v-for="i in project.invoices" :key="i.id" class="list-group-item d-flex align-items-center gap-3">
                <span class="bc-org" aria-hidden="true"><i class="bi bi-receipt"></i></span>
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold text-break">
                    <RouterLink :to="invoiceTo(i)" class="link-body-emphasis">{{ invoiceName(i) }}</RouterLink>
                  </div>
                  <div class="small text-body-secondary">{{ invoiceSub(i) }}</div>
                </div>
                <div class="text-end flex-none">
                  <span class="bc-money">{{ words.amount(i.total, project.currency) }}</span>
                  <div class="mt-1">
                    <StatusBadge v-if="i.status === 'draft'">{{ t("projects.page.statuses.draft") }}</StatusBadge>
                    <StatusBadge v-else-if="i.status === 'paid'" status="paid">{{
                      t("projects.page.statuses.paid")
                    }}</StatusBadge>
                    <StatusBadge v-else-if="overdueNow(i)" status="overdue">{{
                      t("projects.page.statuses.overdue")
                    }}</StatusBadge>
                    <StatusBadge v-else status="due">{{ t("projects.page.statuses.due") }}</StatusBadge>
                  </div>
                </div>
              </li>
            </ul>
            <div v-else class="card-body small text-body-secondary">{{ t("projects.page.noInvoices") }}</div>
          </div>
          <template v-else-if="part === 'details'">
            <div class="card" data-test="details">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("projects.page.details") }}</h2>
                </div>
                <div v-if="canManage" class="bc-acts">
                  <button
                    type="button"
                    class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                    @click="editing = true"
                  >
                    <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("projects.page.editDetails") }}
                  </button>
                </div>
              </div>
              <div class="card-body">
                <dl class="bc-dl">
                  <dt>{{ t("projects.page.customer") }}</dt>
                  <dd>
                    <RouterLink
                      v-if="project.customer"
                      :to="{ name: 'admin-customer', params: { slug: project.customer.slug } }"
                      class="fw-semibold link-body-emphasis"
                      >{{ project.customer.name }}</RouterLink
                    >
                    <span v-else class="text-body-secondary">{{ t("projects.page.noneInternal") }}</span>
                  </dd>
                  <dt>{{ t("projects.page.billing") }}</dt>
                  <dd>{{ internal ? t("projects.page.notBilled") : words.billing(project) }}</dd>
                  <dt>{{ t("projects.page.budget") }}</dt>
                  <dd>
                    <template v-if="project.budget_minutes !== null">{{
                      words.hours(project.budget_minutes)
                    }}</template>
                    <span v-else class="text-body-secondary">{{ t("projects.page.none") }}</span>
                  </dd>
                  <dt>{{ t("projects.page.lead") }}</dt>
                  <dd>
                    <template v-if="project.lead">{{ project.lead.name }}</template>
                    <span v-else class="text-body-secondary">{{ t("projects.page.nobody") }}</span>
                  </dd>
                  <dt>{{ t("projects.page.due") }}</dt>
                  <dd>
                    <template v-if="project.due_on">{{ dayAndYear(project.due_on) }}</template>
                    <span v-else class="text-body-secondary">{{ t("projects.page.none") }}</span>
                  </dd>
                  <template v-if="project.billing === 'hourly'">
                    <dt>{{ t("projects.page.started") }}</dt>
                    <dd>{{ dayAndYear(project.started_on) }}</dd>
                  </template>
                </dl>
                <template v-if="ownFields.length > 0">
                  <hr />
                  <div class="bc-label mb-2">{{ t("customFields.card") }}</div>
                  <CustomFieldList :fields="ownFields" :values="project.fields" data-test="custom-fields" />
                </template>
              </div>
            </div>
            <div v-if="customFields.error.value" class="alert alert-danger mb-0" role="alert">
              {{ customFields.error.value }}
            </div>
          </template>
          <template v-else>
            <div v-if="fixed && project.budget_minutes" class="card" data-test="budget">
              <div class="card-header">
                <div class="min-w-0">
                  <h2>{{ t("projects.page.budget") }}</h2>
                </div>
              </div>
              <div class="card-body">
                <HoursUsed :logged="project.logged_minutes" :budget="project.budget_minutes" />
                <div class="d-flex flex-wrap justify-content-between gap-2 small text-body-secondary mt-2">
                  <span>{{ t("projects.page.budgetLogged", { hours: words.hours(project.logged_minutes) }) }}</span>
                  <span>{{
                    project.logged_minutes > project.budget_minutes
                      ? t("projects.page.budgetOver", {
                          hours: words.hours(project.logged_minutes - project.budget_minutes),
                        })
                      : t("projects.page.budgetLeft", {
                          hours: words.hours(project.budget_minutes - project.logged_minutes),
                        })
                  }}</span>
                </div>
              </div>
            </div>
          </template>
        </template>
      </div>
    </div>

    <ProjectModal v-if="canManage" v-model:open="editing" :project="project" @saved="saved" />
    <InvoiceTimeModal v-if="canInvoice && hourly" v-model:open="invoicing" :project="project.id" :send="sendTime" />
    <TaskModal
      v-if="canManage"
      v-model:open="taskOpen"
      :project-id="project.id"
      :task="shownTask"
      @saved="taskSaved"
      @removed="taskRemoved"
    />
  </template>
</template>
