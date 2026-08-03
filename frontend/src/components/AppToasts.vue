<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import { useToastsStore } from "@/stores/toasts";

// The short notices of the whole page, at its top right under the bar, as the drawings place them: what was done
// ("Saved"), or what went wrong. A notice with more to say leads with what happened, in bold ("Password changed. You
// were signed out on your phone."). Each has a mark as well as its colour, so that colour is never the only way to tell
// them apart, and each is read out as it comes. A notice drawn with a mark of its own has it in place of its kind's.
const toasts = useToastsStore();
const { t } = useI18n();

const icons = {
  success: "bi-check-circle-fill",
  danger: "bi-exclamation-triangle-fill",
} as const;
</script>

<template>
  <div class="bc-toasts" aria-live="polite">
    <div v-for="toast in toasts.items" :key="toast.id" class="toast show" role="status">
      <div class="d-flex align-items-start gap-2 p-3">
        <i
          class="bi flex-none mt-1"
          :class="[toast.icon ? `bi-${toast.icon}` : icons[toast.kind], `text-${toast.kind}`]"
          aria-hidden="true"
        ></i>
        <div class="flex-grow-1 small text-break">
          <template v-if="toast.detail"
            ><b>{{ toast.message }}</b> {{ toast.detail }}</template
          >
          <template v-else>{{ toast.message }}</template>
        </div>
        <button
          type="button"
          class="btn-close bc-toast-close"
          :aria-label="t('toasts.dismiss')"
          @click="toasts.dismiss(toast.id)"
        ></button>
      </div>
    </div>
  </div>
</template>
