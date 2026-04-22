<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { runNow, type SubscriptionPage } from "@/features/subscriptions/api";
import { useSubscriptionAction } from "@/features/subscriptions/composables/useSubscriptionAction";
import { calendarDay, monthName } from "@/utils/dates";

// Run now, and Start now for a subscription not started yet, asked first, as each makes an invoice that may be emailed
// at once: the run it makes, the month that bills, and how its invoice goes, emailed to to or kept as a draft. The
// drawing has the buttons and no window; this one says what they do before they do it.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage; to: string }>();
const emit = defineEmits<{ done: [page: SubscriptionPage] }>();
const { t } = useI18n();
const { busy, formError, send, reset, closed } = useSubscriptionAction(
  open,
  [],
  () => "",
  (page) => emit("done", page),
);

const starting = computed(() => props.sub.status === "scheduled");
// The run it makes: a scheduled one's first is today's, billing this month; an active one's next bills its own.
const runOn = computed(() => (starting.value ? props.sub.today : (props.sub.next[0]?.on ?? props.sub.today)));
const title = computed(() =>
  starting.value
    ? t("subscriptions.view.startNowTitle")
    : t("subscriptions.view.runNowTitle", { day: calendarDay(runOn.value) }),
);
const body = computed(() => {
  const month = monthName(runOn.value);
  const key = `subscriptions.view.${starting.value ? "startNow" : "runNow"}${props.sub.send_itself ? "Emailed" : "Draft"}`;
  return t(key, { month, to: props.to });
});

watch(open, (now) => {
  if (now) {
    reset();
  }
});

function submit(): void {
  void send(() => runNow(props.sub.id));
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="submit" @closed="closed">
    <p class="mb-0">{{ body }}</p>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("subscriptions.view.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="busy">
        <i class="bi bi-play-fill" aria-hidden="true"></i
        >{{ starting ? t("subscriptions.view.startNow") : t("subscriptions.view.runNow") }}
      </button>
    </template>
  </BaseModal>
</template>
