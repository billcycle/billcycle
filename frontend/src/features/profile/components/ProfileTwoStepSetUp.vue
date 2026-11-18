<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import TwoStepSteps from "@/features/two-step/components/TwoStepSteps.vue";
import { useTwoStepSetUp } from "@/features/two-step/composables/useTwoStepSetUp";
import type { Staff } from "@/stores/adminSession";

// Setting two-step sign-in up from the profile, in the drawing's window: on a new phone, for somebody who has set it up,
// whose old phone and old backup codes go on working until it is finished; or now, for somebody signed in since before
// it was turned on. A new key is made each time it opens. Finished, it closes, and says so.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ me: Staff }>();
const toasts = usePageToasts();
const { t } = useI18n();
const setUp = useTwoStepSetUp(open);
const { begun, code, error, failed, ended, busy } = setUp;

// Whether it is a new phone, as the window opens: finishing sets it up, and the window keeps its words as it closes.
const newPhone = ref(false);

watch(
  open,
  (now) => {
    if (now) {
      newPhone.value = props.me.two_step.set_up;
      begun.value = null;
      void setUp.begin();
    }
  },
  { immediate: true },
);

async function finish(): Promise<void> {
  const me = await setUp.finish();
  if (me) {
    open.value = false;
    if (newPhone.value) {
      toasts.success(t("twoStep.setUp.doneNewPhone"), t("twoStep.setUp.doneDetail"));
    } else {
      toasts.success(t("twoStep.setUp.done"));
    }
  }
}

const title = computed(() => (newPhone.value ? t("twoStep.setUp.newPhoneTitle") : t("twoStep.setUp.title")));
</script>

<template>
  <BaseModal v-model:open="open" :title="title" size="lg" @submit="finish">
    <p class="text-body-secondary">{{ newPhone ? t("twoStep.setUp.newPhoneLead") : t("twoStep.setUp.nowLead") }}</p>
    <div v-if="failed" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        {{ failed }}
        <button
          v-if="ended || !begun"
          type="button"
          class="btn btn-link p-0 align-baseline bc-small-link"
          :disabled="busy"
          @click="setUp.begin"
        >
          {{ t("twoStep.setUp.startAgain") }}
        </button>
      </div>
    </div>
    <TwoStepSteps
      v-if="begun && !ended"
      v-model:code="code"
      :begun="begun"
      :username="me.username"
      :new-phone="newPhone"
      :error="error"
    />
    <p v-else-if="busy" class="text-body-secondary d-flex align-items-center gap-2 mb-0" role="status">
      <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("twoStep.setUp.reading") }}
    </p>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !begun || ended">
        {{ t("twoStep.setUp.finish") }}
      </button>
    </template>
  </BaseModal>
</template>
