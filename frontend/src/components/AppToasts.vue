<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import { useToastsStore } from "@/stores/toasts";

// The short notices of the whole page, in a corner: what was done ("Saved"), or what went wrong. Each has a mark as
// well as its colour, so that colour is never the only way to tell them apart, and each is read out as it comes.
const toasts = useToastsStore();
const { t } = useI18n();

const icons = {
  success: "bi-check-circle-fill",
  danger: "bi-exclamation-triangle-fill",
} as const;
</script>

<template>
  <div class="toast-container position-fixed bottom-0 end-0 p-3" aria-live="polite">
    <div
      v-for="toast in toasts.items"
      :key="toast.id"
      class="toast show mb-2"
      :class="`border-${toast.kind}`"
      role="status"
    >
      <div class="toast-body d-flex align-items-start gap-2">
        <i class="bi mt-1" :class="[icons[toast.kind], `text-${toast.kind}`]" aria-hidden="true"></i>
        <div class="flex-grow-1 text-break">
          <div>{{ toast.message }}</div>
          <div v-if="toast.detail" class="small text-body-secondary font-monospace mt-1">{{ toast.detail }}</div>
        </div>
        <button
          type="button"
          class="btn-close"
          :aria-label="t('toasts.dismiss')"
          @click="toasts.dismiss(toast.id)"
        ></button>
      </div>
    </div>
  </div>
</template>
