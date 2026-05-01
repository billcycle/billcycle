<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { reactive, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { keepGoing, type SubscriptionPage } from "@/features/subscriptions/api";
import { useSubscriptionAction } from "@/features/subscriptions/composables/useSubscriptionAction";
import { calendarDay, monthName } from "@/utils/dates";

// Keeping going a subscription its customer cancelled, which staff do only when the customer asks them to: the window
// says the run it makes again, on day, and asks how the customer asked, which Activity keeps with the entry. The drawing
// has the button alone; its note says staff note how the customer asked, so the window asks for it, and the server
// will not keep it going without it.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage; day: string }>();
const emit = defineEmits<{ done: [page: SubscriptionPage] }>();
const { t } = useI18n();
const ids = { how: useId(), help: useId() };

const form = reactive({ how: "" });
const { busy, fieldError, formError, send, reset, closed } = useSubscriptionAction(
  open,
  ["how"],
  (field) => (field === "how" ? form.how : ""),
  (page) => emit("done", page),
);

watch(open, (now) => {
  if (now) {
    form.how = "";
    reset();
  }
});

function submit(): void {
  if (!form.how.trim()) {
    return;
  }
  void send(() => keepGoing(props.sub.id, form.how.trim()));
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('subscriptions.view.keepTitle')" @submit="submit" @closed="closed">
    <p>{{ t("subscriptions.view.keepBody", { month: monthName(day), day: calendarDay(day) }) }}</p>
    <div class="mb-0">
      <label class="form-label" :for="ids.how">{{ t("subscriptions.view.keepHow") }}</label>
      <input
        :id="ids.how"
        v-model="form.how"
        class="form-control"
        :class="{ 'is-invalid': fieldError('how') }"
        :placeholder="t('subscriptions.view.keepHowPlaceholder')"
        :aria-describedby="ids.help"
        maxlength="200"
        required
      />
      <div v-if="fieldError('how')" class="invalid-feedback">{{ fieldError("how") }}</div>
      <div :id="ids.help" class="form-text">{{ t("subscriptions.view.keepHowHelp") }}</div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("subscriptions.view.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !form.how.trim()">
        {{ t("subscriptions.view.keepIt") }}
      </button>
    </template>
  </BaseModal>
</template>
