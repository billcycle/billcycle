<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { skipRun, type SubscriptionPage } from "@/features/subscriptions/api";
import { useSubscriptionAction } from "@/features/subscriptions/composables/useSubscriptionAction";
import { calendarDay, longDay, monthName } from "@/utils/dates";

// Skipping the next run, in the drawing's window: what is not made and when the next run is, whether to email contact
// that the month is skipped (ticked, as drawn), and why, which the history keeps and the customer is not told.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage; contact: string }>();
const emit = defineEmits<{ done: [page: SubscriptionPage] }>();
const { t } = useI18n();
const ids = { email: useId(), why: useId() };

const form = reactive({ email: true, why: "" });
const { busy, fieldError, formError, send, reset, closed } = useSubscriptionAction(
  open,
  ["why"],
  (field) => (field === "why" ? form.why : ""),
  (page) => emit("done", page),
);
const on = computed(() => props.sub.next_run_on ?? props.sub.today);
const next = computed(() => props.sub.skip_to ?? on.value);

watch(open, (now) => {
  if (now) {
    Object.assign(form, { email: true, why: "" });
    reset();
  }
});

function submit(): void {
  void send(() => skipRun(props.sub.id, { email: form.email, why: form.why }));
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('subscriptions.view.skipTitle', { day: calendarDay(on) })"
    @submit="submit"
    @closed="closed"
  >
    <p>{{ t("subscriptions.view.skipBody", { date: longDay(on), next: longDay(next) }) }}</p>
    <div class="form-check">
      <input :id="ids.email" v-model="form.email" class="form-check-input" type="checkbox" />
      <label class="form-check-label" :for="ids.email">{{
        t("subscriptions.view.skipEmail", { contact, month: monthName(on) })
      }}</label>
    </div>
    <div class="mt-3 mb-0">
      <label class="form-label" :for="ids.why"
        >{{ t("subscriptions.view.skipWhy") }}
        <span class="text-body-secondary fw-normal">{{ t("subscriptions.view.optional") }}</span></label
      >
      <input
        :id="ids.why"
        v-model="form.why"
        class="form-control"
        :class="{ 'is-invalid': fieldError('why') }"
        :placeholder="t('subscriptions.view.skipWhyPlaceholder')"
        maxlength="500"
      />
      <div v-if="fieldError('why')" class="invalid-feedback">{{ fieldError("why") }}</div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("subscriptions.view.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="busy">
        <i class="bi bi-skip-forward" aria-hidden="true"></i
        >{{ t("subscriptions.view.skipDay", { day: calendarDay(on) }) }}
      </button>
    </template>
  </BaseModal>
</template>
