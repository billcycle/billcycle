<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import CustomFieldList from "@/components/CustomFieldList.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { getCustomFields } from "@/features/custom-fields/api";
import { changeTask, getProject, type Opened, type Task } from "@/features/projects/api";
import ProjectModal from "@/features/projects/components/ProjectModal.vue";
import TaskModal from "@/features/projects/components/TaskModal.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, dayAndYear, fromToday } from "@/utils/dates";

// One project, as drawn for each way of billing one. The head says who it is for, how it is billed and who leads it,
// with where it stands beside its name; an internal project says it is the business's own, and a notice says its time
// is never invoiced.
//
// A fixed price's figures are its price, its milestones added up, and what is still to invoice of it, in how many
// milestones and the next day one is invoiced on; its Milestones card lists each, with its amount, the day it is
// invoiced on or what it waits for, and whether it is scheduled or waits, with their total under them. A project by
// the hour, or an internal one, has the day it is due as its figure, and how far off it is. The Tasks card lists what
// there is to do, ticked off as it is done, with how many are; Details has the rest, and what the project holds in the
// business's own fields on projects, under Custom fields, as a customer's Details card has theirs.
//
// For the roles that manage projects, Edit project, and Details' Edit, open the project's window, where it is marked
// done or reopened too; the Tasks card's Add opens a task's window, a task's name opens it to rename or remove it, and
// the mark beside the name ticks it off, or not.
//
// What waits for time to be logged and invoiced is left out until it is: the Time card, Log time and the hours of each
// task; the hours used of the budget, the Budget card and the price per hour so far; and what is on a draft or
// invoiced, the Invoices card, Invoice unbilled time, Invoice a milestone and Invoice now. So a fixed price's Tasks
// card is shown only once it has tasks: its time is logged against its milestones.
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
  if (!fixed.value) {
    return due;
  }
  // The next day a milestone still to invoice is invoiced on, the soonest from today on, as the list's figure
  // counts it: a day gone is no longer next, though its milestone is still to invoice.
  const next = p.milestones
    .map((m) => m.due_on)
    .filter((on) => on !== "" && on >= p.today)
    .sort()[0];
  const n = p.milestones_left;
  return [
    { label: t("projects.page.price"), value: words.amount(p.price, p.currency), icon: "tag" },
    {
      label: t("projects.page.stillToInvoice"),
      value: words.amount(p.to_invoice, p.currency),
      sub: next
        ? t("projects.page.leftNext", { n, day: calendarDay(next) }, n)
        : t("projects.milestonesLeft", { n }, n),
      icon: "flag",
    },
  ];
});

const done = computed(() => project.value?.tasks.filter((task) => task.done).length ?? 0);
const showTasks = computed(() => project.value !== null && (!fixed.value || project.value.tasks.length > 0));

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
    actError.value = errorMessage(e);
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
    <template v-if="project && canManage" #actions>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="editing = true"
      >
        <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("projects.page.edit") }}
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
                </tr>
              </thead>
              <tbody>
                <tr v-for="m in project.milestones" :key="m.id">
                  <td>
                    <span class="fw-semibold">{{ m.name }}</span>
                  </td>
                  <td class="bc-money">{{ words.amount(m.amount, project.currency) }}</td>
                  <td class="d-none d-md-table-cell">
                    <span v-if="m.due_on" class="bc-num text-nowrap">{{ calendarDay(m.due_on) }}</span>
                    <template v-else>{{ m.waits_for }}</template>
                  </td>
                  <td>
                    <StatusBadge v-if="m.status === 'pending'" status="pending">{{
                      t("projects.page.statuses.pending")
                    }}</StatusBadge>
                    <StatusBadge v-else tone="accent">{{ t("projects.page.statuses.scheduled") }}</StatusBadge>
                  </td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ t("projects.page.total") }}</td>
                  <td class="bc-money">{{ words.amount(project.price, project.currency) }}</td>
                  <td class="d-none d-md-table-cell"></td>
                  <td></td>
                </tr>
              </tfoot>
            </table>
          </div>
        </div>

        <div v-if="showTasks" class="card" data-test="tasks">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("projects.page.tasks") }}</h2>
              <p v-if="project.tasks.length" class="bc-sub">
                {{ t("projects.page.tasksDone", { done, n: project.tasks.length }) }}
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
            <li v-for="task in project.tasks" :key="task.id" class="list-group-item d-flex align-items-center gap-2">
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
            </li>
          </ul>
          <div v-else class="card-body small text-body-secondary">{{ t("projects.page.noTasks") }}</div>
        </div>
      </div>

      <div class="col-xl-4 d-grid gap-4 align-content-start">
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
                <template v-if="project.budget_minutes !== null">{{ words.hours(project.budget_minutes) }}</template>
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
      </div>
    </div>

    <ProjectModal v-if="canManage" v-model:open="editing" :project="project" @saved="saved" />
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
