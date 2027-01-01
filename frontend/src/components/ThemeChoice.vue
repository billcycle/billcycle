<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import { modes, useThemeStore } from "@/stores/theme";

// The colour mode as the three choices it is, Light, Dark and System, in a small button group whose chosen button is
// pressed, as the drawings show it. A choice applies at once and is kept in this browser.
const theme = useThemeStore();
const { t } = useI18n();
</script>

<template>
  <div class="btn-group btn-group-sm" role="group" :aria-label="t('theme.label')">
    <button
      v-for="m in modes"
      :key="m"
      type="button"
      class="btn btn-outline-secondary"
      :class="{ active: theme.mode === m }"
      :aria-pressed="theme.mode === m"
      @click="theme.setMode(m)"
    >
      {{ t(`theme.${m}`) }}
    </button>
  </div>
</template>
