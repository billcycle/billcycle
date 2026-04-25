<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { pauseSubscription, type SubscriptionPage } from "@/features/subscriptions/api";
import { useSubscriptionAction } from "@/features/subscriptions/composables/useSubscriptionAction";
import { addDays } from "@/utils/dates";

// Pausing a subscription until a day after today, which it runs again from by itself. The drawing has the button and
// the paused page, and no window: this one asks for the day, which the notes call pausing until a date.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage }>();
const emit = defineEmits<{ done: [page: SubscriptionPage] }>();
const { t } = useI18n();
const id = useId();

const form = reactive({ until: "" });
const { busy, fieldError, formError, send, reset, closed } = useSubscriptionAction(
  open,
  ["until"],
  (field) => (field === "until" ? form.until : ""),
  (page) => emit("done", page),
);
// The first day it may be paused until is tomorrow, where the business is.
const min = computed(() => addDays(props.sub.today, 1));

watch(open, (now) => {
  if (now) {
    form.until = "";
    reset();
  }
});

function submit(): void {
  if (form.until) {
    void send(() => pauseSubscription(props.sub.id, form.until));
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('subscriptions.view.pauseTitle')" @submit="submit" @closed="closed">
    <p>{{ t("subscriptions.view.pauseBody") }}</p>
    <div class="mb-0">
      <label class="form-label" :for="id">{{ t("subscriptions.view.pauseUntil") }}</label>
      <input
        :id="id"
        v-model="form.until"
        type="date"
        class="form-control"
        :class="{ 'is-invalid': fieldError('until') }"
        :min="min"
        required
      />
      <div v-if="fieldError('until')" class="invalid-feedback">{{ fieldError("until") }}</div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("subscriptions.view.cancel") }}
      </button>
      <button
        type="submit"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="busy || !form.until"
      >
        <i class="bi bi-pause-fill" aria-hidden="true"></i>{{ t("subscriptions.view.pauseIt") }}
      </button>
    </template>
  </BaseModal>
</template>
