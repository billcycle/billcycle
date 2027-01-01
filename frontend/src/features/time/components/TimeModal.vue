<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import { hoursTyped } from "@/features/projects/composables/useProjectWords";
import {
  changeTime,
  getChoices,
  logTime,
  startTimer,
  type Choice,
  type Choices,
  type Entry,
  type EntryForm,
  type Listed,
  type Timer,
} from "@/features/time/api";
import { typedTime } from "@/features/time/hours";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";
import { keepTyped } from "@/utils/typed";

// The window time is added in, as drawn: who, the day, the project and its task, how long, a note and whether it is
// billable; Add another keeps it open for the next, with the same person, day and project. The same window changes time
// logged (Edit, from the Day view), and starts a timer, which needs no person, day or length: a timer is its starter's,
// and runs from now.
//
// Who lists whoever logs time, and only Admins and Billing choose: anybody else logs their own. Project lists No
// project and the projects under way, each with its customer, and Task the chosen project's tasks, done ones too, the
// first not done chosen; a fixed price's time is logged against a milestone, so for one it lists its milestones. Hours
// takes hours ("1.5"), hours and minutes ("1:30"), or a start and an end ("1:00–2:30"). Billable is the project's to say
// unless it is billed by the hour: a fixed price's time is in its price, and an internal project's, or time on no
// project, never is; by the hour, it is billable unless switched off.
//
// mode is add, edit or timer; entry is the time Edit changes; project and day are what Add time starts from, the
// project a page is about and the day the Time page shows.
const open = defineModel<boolean>("open", { required: true });
const props = withDefaults(
  defineProps<{
    mode: "add" | "edit" | "timer";
    entry?: Listed | null;
    project?: number | null;
    day?: string;
  }>(),
  { entry: null, project: null, day: "" },
);
// saved names whose the time is, and says whether the window stays open for another.
const emit = defineEmits<{
  saved: [entry: Entry, name: string, another: boolean];
  started: [timer: Timer];
  closed: [];
}>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot(open);
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const ids = {
  who: useId(),
  whoHelp: useId(),
  date: useId(),
  project: useId(),
  part: useId(),
  hours: useId(),
  hoursHelp: useId(),
  note: useId(),
  billable: useId(),
  billableHelp: useId(),
};
const hoursInput = useTemplateRef<HTMLInputElement>("hoursInput");
const projectSelect = useTemplateRef<HTMLSelectElement>("projectSelect");

const others = computed(() => session.can("time.edit_others"));
const choices = ref<Choices | null>(null);
const loadError = ref("");
const error = reactive({ field: "", message: "" });
const busy = ref(false);
const form = reactive({
  staff: 0,
  day: "",
  project: null as number | null,
  part: null as number | null,
  hours: "",
  note: "",
  billable: true,
});

// The projects to choose from: those under way, and the one the time being changed is on, under way or not, as time
// may stay on a project marked done.
const projects = computed<Choice[]>(() => {
  const offered = choices.value?.projects ?? [];
  const on = props.mode === "edit" ? props.entry?.project : null;
  if (!on || offered.some((p) => p.id === on.id)) {
    return offered;
  }
  const task = props.entry?.task;
  const milestone = props.entry?.milestone;
  return [
    ...offered,
    { ...on, tasks: task ? [{ ...task, done: false }] : [], milestones: milestone ? [milestone] : [] },
  ];
});
const chosen = computed(() => projects.value.find((p) => p.id === form.project) ?? null);
const fixed = computed(() => chosen.value?.billing === "fixed");
// A fixed price's milestones, or any other project's tasks, as Task offers them.
const parts = computed(() => (fixed.value ? (chosen.value?.milestones ?? []) : (chosen.value?.tasks ?? [])));
const people = computed(() => choices.value?.people ?? []);

const title = computed(() =>
  t({ add: "time.window.addTitle", edit: "time.window.editTitle", timer: "time.window.timerTitle" }[props.mode]),
);

// The project's first task not done, or its first milestone: what Task chooses for a project newly chosen.
function firstPart(p: Choice | null): number | null {
  if (!p) {
    return null;
  }
  if (p.billing === "fixed") {
    return p.milestones[0]?.id ?? null;
  }
  return (p.tasks.find((task) => !task.done) ?? p.tasks[0])?.id ?? null;
}

// A project chosen by the person chooses its first task, and whether its time is billable as its billing says.
function pickProject(id: number | null): void {
  form.project = id;
  form.part = firstPart(chosen.value);
  form.billable = chosen.value?.billing !== "internal" && chosen.value !== null;
}

const billableLocked = computed(() => chosen.value?.billing !== "hourly");
const billableOn = computed(() => (billableLocked.value ? chosen.value?.billing === "fixed" : form.billable));
const billableHelp = computed(() => {
  const p = chosen.value;
  if (!p) {
    return t("time.window.noProjectNot");
  }
  switch (p.billing) {
    case "hourly":
      return t("time.window.billableAt", { rate: money(p.rate, p.currency, locale.value) });
    case "fixed":
      return t("time.window.inThePrice");
    default:
      return t("time.window.internalNot");
  }
});

// What the window shows each time it opens: the time being changed, or a fresh start from the person signed in, the day
// given or today, and the project given, if it is one under way.
function reset(): void {
  Object.assign(error, { field: "", message: "" });
  const e = props.mode === "edit" ? props.entry : null;
  const today = choices.value?.today ?? "";
  if (e) {
    Object.assign(form, {
      staff: e.staff_id,
      day: e.worked_on,
      project: e.project_id,
      part: e.milestone_id ?? e.task_id,
      hours: hoursTyped(e.minutes, locale.value),
      note: e.note,
      billable: e.billable,
    });
    return;
  }
  Object.assign(form, {
    staff: session.me?.id ?? 0,
    day: props.day && today && props.day <= today ? props.day : today,
    hours: "",
    note: "",
  });
  pickProject(projects.value.some((p) => p.id === props.project) ? props.project : null);
}

watch(
  open,
  async (isOpen) => {
    if (!isOpen) {
      return;
    }
    loadError.value = "";
    Object.assign(error, { field: "", message: "" });
    if (choices.value === null) {
      try {
        choices.value = await getChoices();
      } catch (e) {
        loadError.value = errorMessage(e);
        return;
      }
    }
    reset();
  },
  { immediate: true },
);

function focus(): void {
  if (props.mode === "timer") {
    projectSelect.value?.focus();
  } else {
    hoursInput.value?.focus();
  }
}

const fieldError = (field: string): string => (error.field === field ? error.message : "");
const partField = computed(() => (fixed.value ? "milestone" : "task"));
const formError = computed(() =>
  error.message && !["staff", "worked_on", "project", "task", "milestone", "minutes", "note"].includes(error.field)
    ? error.message
    : "",
);

function entryForm(minutes: number): EntryForm {
  return {
    staff: others.value ? form.staff : null,
    worked_on: form.day,
    project: form.project,
    task: fixed.value ? null : form.part,
    milestone: fixed.value ? form.part : null,
    minutes,
    note: form.note,
    billable: billableOn.value,
  };
}

// save keeps what the window says; another keeps it open for the next entry, with the same person, day and project, and
// with what of the next was typed while this one was being kept.
async function save(another = false): Promise<void> {
  if (busy.value || choices.value === null) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  busy.value = true;
  try {
    if (props.mode === "timer") {
      tell(
        "started",
        await startTimer({
          project: form.project,
          task: fixed.value ? null : form.part,
          milestone: fixed.value ? form.part : null,
          note: form.note,
          billable: billableOn.value,
        }),
      );
      return;
    }
    const minutes = typedTime(form.hours, locale.value);
    if (minutes === undefined) {
      Object.assign(error, { field: "minutes", message: t("time.window.hoursUnread") });
      return;
    }
    const e = props.mode === "edit" ? props.entry : null;
    const take = keepTyped(form);
    const kept = e ? await changeTime(e.id, entryForm(minutes ?? 0)) : await logTime(entryForm(minutes ?? 0));
    const name = people.value.find((m) => m.id === kept.staff_id)?.name ?? e?.person.name ?? session.me?.name ?? "";
    tell("saved", kept, name, another);
    if (another) {
      take({ hours: "", note: "" });
      hoursInput.value?.focus();
    }
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="save()" @shown="focus" @closed="emit('closed')">
    <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
    <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
    <div v-if="choices" class="row g-3">
      <template v-if="mode !== 'timer'">
        <div class="col-md-6">
          <label class="form-label" :for="ids.who">{{ t("time.window.who") }}</label>
          <select
            :id="ids.who"
            v-model="form.staff"
            class="form-select"
            :class="{ 'is-invalid': fieldError('staff') }"
            :disabled="!others"
            :aria-describedby="ids.whoHelp"
          >
            <option v-for="m in people" :key="m.id" :value="m.id">{{ m.name }}</option>
            <option v-if="!people.some((m) => m.id === form.staff)" :value="form.staff">
              {{ entry?.person.name ?? session.me?.name }}
            </option>
          </select>
          <div v-if="fieldError('staff')" class="invalid-feedback">{{ fieldError("staff") }}</div>
          <div :id="ids.whoHelp" class="form-text">{{ t("time.window.whoHelp") }}</div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.date">{{ t("time.window.date") }}</label>
          <input
            :id="ids.date"
            v-model="form.day"
            type="date"
            class="form-control"
            :class="{ 'is-invalid': fieldError('worked_on') }"
            :max="choices.today"
            required
          />
          <div v-if="fieldError('worked_on')" class="invalid-feedback">{{ fieldError("worked_on") }}</div>
        </div>
      </template>
      <div class="col-12">
        <label class="form-label" :for="ids.project">{{ t("time.window.project") }}</label>
        <select
          :id="ids.project"
          ref="projectSelect"
          :value="form.project ?? ''"
          class="form-select"
          :class="{ 'is-invalid': fieldError('project') }"
          @change="pickProject(Number(($event.target as HTMLSelectElement).value) || null)"
        >
          <option value="">{{ t("time.window.noProject") }}</option>
          <option v-for="p in projects" :key="p.id" :value="p.id">
            {{ t("time.window.option", { name: p.name, customer: p.customer?.name ?? t("time.window.internal") }) }}
          </option>
        </select>
        <div v-if="fieldError('project')" class="invalid-feedback">{{ fieldError("project") }}</div>
      </div>
      <div v-if="parts.length > 0" class="col-12">
        <label class="form-label" :for="ids.part">{{
          fixed ? t("time.window.milestone") : t("time.window.task")
        }}</label>
        <select :id="ids.part" v-model="form.part" class="form-select" :class="{ 'is-invalid': fieldError(partField) }">
          <option v-for="part in parts" :key="part.id" :value="part.id">{{ part.name }}</option>
        </select>
        <div v-if="fieldError(partField)" class="invalid-feedback">{{ fieldError(partField) }}</div>
      </div>
      <div v-if="mode !== 'timer'" class="col-md-4">
        <label class="form-label" :for="ids.hours">{{ t("time.window.hours") }}</label>
        <div class="input-group" :class="{ 'has-validation': fieldError('minutes') }">
          <input
            :id="ids.hours"
            ref="hoursInput"
            v-model="form.hours"
            class="form-control text-end"
            :class="{ 'is-invalid': fieldError('minutes') }"
            :aria-describedby="ids.hoursHelp"
            required
          />
          <span class="input-group-text">{{ t("time.window.unit") }}</span>
          <div v-if="fieldError('minutes')" class="invalid-feedback">{{ fieldError("minutes") }}</div>
        </div>
        <div :id="ids.hoursHelp" class="form-text">{{ t("time.window.hoursHelp") }}</div>
      </div>
      <div :class="mode === 'timer' ? 'col-12' : 'col-md-8'">
        <label class="form-label" :for="ids.note">
          {{ t("time.window.note") }}
          <span class="text-body-secondary fw-normal">{{ t("time.window.optional") }}</span>
        </label>
        <input
          :id="ids.note"
          v-model="form.note"
          class="form-control"
          :class="{ 'is-invalid': fieldError('note') }"
          maxlength="500"
        />
        <div v-if="fieldError('note')" class="invalid-feedback">{{ fieldError("note") }}</div>
      </div>
      <div class="col-12">
        <div class="form-check form-switch">
          <input
            :id="ids.billable"
            :checked="billableOn"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :disabled="billableLocked"
            :aria-describedby="ids.billableHelp"
            @change="form.billable = ($event.target as HTMLInputElement).checked"
          />
          <label class="form-check-label" :for="ids.billable">{{ t("time.window.billable") }}</label>
          <div :id="ids.billableHelp" class="form-text mt-0">{{ billableHelp }}</div>
        </div>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("time.window.cancel") }}
      </button>
      <button
        v-if="mode === 'add'"
        type="button"
        class="btn btn-outline-secondary"
        :disabled="busy || !choices"
        @click="save(true)"
      >
        {{ t("time.window.addAnother") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !choices">
        {{ t({ add: "time.window.add", edit: "time.window.save", timer: "time.window.start" }[mode]) }}
      </button>
    </template>
  </BaseModal>
</template>
