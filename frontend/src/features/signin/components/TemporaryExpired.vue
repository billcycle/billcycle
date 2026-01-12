<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import { shortDay } from "@/utils/dates";

// A temporary password that has been used once already, or was not used within its day: who set it, for which address,
// and who can set a new one. One set on the server (billcycle admins password) names nobody, because nobody in admin
// set it.
const props = defineProps<{ setBy: string; setAt: string; email: string }>();
const emit = defineEmits<{ back: [] }>();
const { t } = useI18n();

const day = computed(() => (props.setAt ? shortDay(props.setAt) : ""));
</script>

<template>
  <div class="text-center mb-4">
    <span
      class="d-inline-flex align-items-center justify-content-center rounded-circle bg-warning-subtle text-warning-emphasis fs-1 mb-3 bc-entry-icon"
    >
      <i class="bi bi-hourglass-bottom" aria-hidden="true"></i>
    </span>
    <h1 class="h2 mb-1">{{ t("expired.title") }}</h1>
  </div>
  <p v-if="setBy">{{ t("expired.setBy", { name: setBy, email, day }) }}</p>
  <p v-else>{{ t("expired.setOnServer", { email, day }) }}</p>
  <p class="mb-4">{{ setBy ? t("expired.askThem", { name: setBy }) : t("expired.askAnAdmin") }}</p>
  <div class="d-grid gap-2">
    <button type="button" class="btn btn-outline-secondary" @click="emit('back')">{{ t("expired.back") }}</button>
  </div>
</template>
