<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import { addTask, changeTask, removeTask, type Task } from "@/features/projects/api";

// The window a task is added in, from the Tasks card's Add, and renamed or taken off the project in, from its name:
// what there is to do, in a few words. Ticking a task off is the card's, beside its name. task is the one being
// changed, or null for a new one, which goes after the others.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ projectId: number; task: Task | null }>();
const emit = defineEmits<{ saved: [task: Task, added: boolean]; removed: [task: Task] }>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot(open);
const { t } = useI18n();
const ids = { name: useId() };
const nameInput = useTemplateRef<HTMLInputElement>("nameInput");

const name = ref("");
const error = reactive({ field: "", message: "" });
const busy = ref(false);

watch(
  () => [open.value, props.task] as const,
  ([isOpen]) => {
    if (isOpen) {
      name.value = props.task?.name ?? "";
      Object.assign(error, { field: "", message: "" });
    }
  },
  { immediate: true },
);

const title = computed(() =>
  props.task ? t("projects.task.editTitle", { name: props.task.name }) : t("projects.task.addTitle"),
);
const nameError = computed(() => (error.field === "name" ? error.message : ""));
const formError = computed(() => (error.message && error.field !== "name" ? error.message : ""));

async function save(): Promise<void> {
  if (busy.value) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  busy.value = true;
  try {
    const task = props.task;
    tell(
      "saved",
      task
        ? await changeTask(props.projectId, task.id, { name: name.value })
        : await addTask(props.projectId, name.value),
      task === null,
    );
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}

async function remove(): Promise<void> {
  const task = props.task;
  if (!task || busy.value) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  busy.value = true;
  try {
    await removeTask(props.projectId, task.id);
    tell("removed", task);
  } catch (e) {
    error.message = whyNot(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="save" @shown="nameInput?.focus()">
    <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
    <label class="form-label" :for="ids.name">
      {{ t("projects.task.name") }} <span class="text-danger" aria-hidden="true">*</span>
    </label>
    <input
      :id="ids.name"
      ref="nameInput"
      v-model="name"
      class="form-control"
      :class="{ 'is-invalid': nameError }"
      required
    />
    <div v-if="nameError" class="invalid-feedback">{{ nameError }}</div>
    <template #footer>
      <button v-if="task" type="button" class="btn btn-outline-danger me-auto" :disabled="busy" @click="remove">
        {{ t("projects.task.remove") }}
      </button>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("projects.task.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy">
        {{ task ? t("projects.task.save") : t("projects.task.add") }}
      </button>
    </template>
  </BaseModal>
</template>
