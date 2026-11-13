<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  getUnbilled,
  lines,
  type Lines,
  type TimeChosen,
  type Unbilled,
  type UnbilledEntry,
} from "@/features/projects/api";
import OverdueNotice from "@/features/projects/components/OverdueNotice.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { timeAmount, timeLines, timeQuantity } from "@/features/projects/invoicing";
import { calendarDay, monthDay, shortWeekday } from "@/utils/dates";
import { thousandthsShown } from "@/utils/thousandths";

// Invoice unbilled time, as drawn: the project's billable time on no invoice, the latest first, every entry chosen to
// begin with, to put on a new draft invoice for its customer; how the lines read, one for all of it, one for each task
// or one for each entry; and how the first of them reads, with what it comes to. Make a draft makes it, which nothing
// sends: send makes the draft, and the page opens it. What the customer owes past due is said over the time, as the
// page says it.
//
// The invoice editor's Time from a project opens it too, to put the time under the lines of the draft being written
// (adding): then it says so, its button adds the time, and when the draft's customer has more than one project with
// time to invoice, a Project field over the time chooses among them, which the drawing leaves out. With more than one
// line to make, the lines after the first are counted under it.
const open = defineModel<boolean>("open", { required: true });
const props = withDefaults(
  defineProps<{
    // The project whose time is offered first.
    project: number;
    // The projects to choose among, in the editor; none on a project's page.
    projects?: { id: number; name: string }[];
    adding?: boolean;
    send: (project: number, chosen: TimeChosen) => Promise<void>;
  }>(),
  { projects: () => [], adding: false },
);
const { t, locale } = useI18n();
const words = useProjectWords();
const whyNot = useWhyNot(open);
const ids = { project: useId(), lines: useId() };

const shown = ref(0);
const unbilled = ref<Unbilled | null>(null);
const loadError = ref("");
const picked = ref<Set<number>>(new Set());
const how = ref<Lines>("all");
const busy = ref(false);
const error = ref("");
let asking: AbortController | null = null;

async function load(id: number): Promise<void> {
  asking?.abort();
  const mine = new AbortController();
  asking = mine;
  unbilled.value = null;
  loadError.value = "";
  try {
    const u = await getUnbilled(id, mine.signal);
    if (asking === mine) {
      unbilled.value = u;
      picked.value = new Set(u.entries.map((e) => e.id));
    }
  } catch (e) {
    if (asking === mine && !mine.signal.aborted) {
      loadError.value = errorMessage(e);
    }
  }
}

// Each opening starts afresh, at the project offered first, every entry chosen, a line for all of it.
watch(
  open,
  (isOpen) => {
    if (isOpen) {
      shown.value = props.project;
      how.value = "all";
      error.value = "";
      void load(props.project);
    }
  },
  { immediate: true },
);
function chooseProject(id: number): void {
  shown.value = id;
  error.value = "";
  void load(id);
}

const entries = computed(() => unbilled.value?.entries ?? []);
const chosen = computed(() => entries.value.filter((e) => picked.value.has(e.id)));
const all = computed(() => entries.value.length > 0 && chosen.value.length === entries.value.length);
const some = computed(() => chosen.value.length > 0 && !all.value);
function pickAll(on: boolean): void {
  picked.value = new Set(on ? entries.value.map((e) => e.id) : []);
}
function pick(e: UnbilledEntry, on: boolean): void {
  const next = new Set(picked.value);
  if (on) {
    next.add(e.id);
  } else {
    next.delete(e.id);
  }
  picked.value = next;
}

const amount = (minor: number): string => words.amount(minor, unbilled.value?.project.currency ?? "USD");
const minutesOf = (list: UnbilledEntry[]): number => list.reduce((n, e) => n + e.minutes, 0);
const made = computed(() =>
  unbilled.value
    ? timeLines(unbilled.value, chosen.value, how.value, {
        all: (project, days) => t("projects.invoicing.detailsAll", { project, days }),
        task: (project) => t("projects.invoicing.detailsTask", { project }),
        entry: (day, who) => t("projects.invoicing.detailsEntry", { day, who }),
        day: monthDay,
      })
    : [],
);
const rate = computed(() => unbilled.value?.project.rate ?? 0);
// What the lines made come to, each to the cent, before tax.
const total = computed(() => made.value.reduce((n, l) => n + timeAmount(l.minutes, rate.value), 0));
const first = computed(() => made.value[0] ?? null);
const firstReads = computed(() =>
  first.value
    ? t("projects.invoicing.reads", {
        quantity: thousandthsShown(timeQuantity(first.value.minutes), locale.value),
        rate: amount(rate.value),
        amount: amount(timeAmount(first.value.minutes, rate.value)),
      })
    : "",
);
const more = computed(() => made.value.length - 1);

async function make(): Promise<void> {
  if (busy.value || chosen.value.length === 0) {
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    await props.send(shown.value, { entries: chosen.value.map((e) => e.id), lines: how.value });
  } catch (e) {
    error.value = whyNot(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('projects.invoicing.title')" size="lg" @submit="make">
    <div v-if="error || loadError" class="alert alert-danger" role="alert">{{ error || loadError }}</div>
    <div v-if="projects.length > 1" class="mb-3">
      <label class="form-label" :for="ids.project">{{ t("projects.invoicing.project") }}</label>
      <select
        :id="ids.project"
        class="form-select"
        :value="shown"
        @change="chooseProject(Number(($event.target as HTMLSelectElement).value))"
      >
        <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
      </select>
    </div>
    <template v-if="unbilled">
      <OverdueNotice
        v-if="unbilled.overdue"
        :customer="unbilled.project.customer.name"
        :overdue="unbilled.overdue"
        :currency="unbilled.project.currency"
        of="time"
      />
      <p class="text-body-secondary">
        {{
          adding
            ? t("projects.invoicing.introAdding", { customer: unbilled.project.customer.name })
            : t("projects.invoicing.intro", { customer: unbilled.project.customer.name })
        }}
      </p>
      <div v-if="entries.length === 0" class="border rounded p-3 mb-4 small text-body-secondary">
        {{ t("projects.invoicing.nothing") }}
      </div>
      <div v-else class="border rounded mb-4">
        <div class="table-responsive">
          <table class="table align-middle mb-0 table-sm">
            <thead>
              <tr>
                <th scope="col" class="text-center">
                  <input
                    class="form-check-input"
                    type="checkbox"
                    :checked="all"
                    :indeterminate="some"
                    :aria-label="t('projects.invoicing.chooseAll')"
                    @change="pickAll(($event.target as HTMLInputElement).checked)"
                  />
                </th>
                <th scope="col">{{ t("projects.page.date") }}</th>
                <th scope="col" class="d-none d-md-table-cell">{{ t("projects.page.who") }}</th>
                <th scope="col">{{ t("projects.page.task") }}</th>
                <th scope="col" class="bc-money">{{ t("projects.page.hours") }}</th>
                <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("projects.page.amount") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="e in entries" :key="e.id">
                <td class="text-center">
                  <input
                    class="form-check-input"
                    type="checkbox"
                    :checked="picked.has(e.id)"
                    :aria-label="t('projects.invoicing.choose', { day: shortWeekday(e.worked_on) })"
                    @change="pick(e, ($event.target as HTMLInputElement).checked)"
                  />
                </td>
                <td>
                  <span class="bc-num text-nowrap">{{ calendarDay(e.worked_on) }}</span>
                </td>
                <td class="d-none d-md-table-cell">{{ e.person.name }}</td>
                <td>
                  <span class="fw-semibold" :class="{ 'text-body-secondary': !e.task }">{{
                    e.task?.name ?? t("projects.page.noTask")
                  }}</span><span v-if="e.note" class="bc-cell-sub">{{ e.note }}</span>
                </td>
                <td class="bc-money">{{ words.qty(e.minutes) }}</td>
                <td class="bc-money d-none d-sm-table-cell">{{ amount(e.amount) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td class="text-center"></td>
                <td>{{ t("projects.page.total") }}</td>
                <td class="d-none d-md-table-cell"></td>
                <td></td>
                <td class="bc-money">{{ words.qty(minutesOf(chosen)) }}</td>
                <td class="bc-money d-none d-sm-table-cell">
                  {{ amount(timeAmount(minutesOf(chosen), rate)) }}
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
      <div class="row g-3">
        <div class="col-md-5">
          <div :id="ids.lines" class="form-label">{{ t("projects.invoicing.lines") }}</div>
          <div class="d-grid gap-1" role="radiogroup" :aria-labelledby="ids.lines">
            <div v-for="l in lines" :key="l" class="form-check">
              <input
                :id="`${ids.lines}-${l}`"
                v-model="how"
                class="form-check-input"
                type="radio"
                :name="ids.lines"
                :value="l"
              />
              <label class="form-check-label" :for="`${ids.lines}-${l}`">{{ t(`projects.invoicing.how.${l}`) }}</label>
            </div>
          </div>
        </div>
        <div class="col-md-7">
          <div class="form-label">{{ t("projects.invoicing.reading") }}</div>
          <div class="bg-body-tertiary border rounded p-3 small" data-test="reads">
            <template v-if="first">
              <div class="d-flex flex-wrap justify-content-between gap-2">
                <b>{{ first.description }}</b><span class="bc-money">{{ firstReads }}</span>
              </div>
              <div class="text-body-secondary mt-1">{{ first.details }}</div>
              <div v-if="more > 0" class="text-body-secondary mt-1">
                {{ t("projects.invoicing.more", { n: more }, more) }}
              </div>
            </template>
            <span v-else class="text-body-secondary">{{ t("projects.invoicing.noneChosen") }}</span>
          </div>
        </div>
      </div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("projects.invoicing.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !unbilled || chosen.length === 0">
        {{
          adding
            ? t("projects.invoicing.add", { amount: amount(total) })
            : t("projects.invoicing.make", { amount: amount(total) })
        }}
      </button>
    </template>
  </BaseModal>
</template>
