<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import "bootstrap/js/dist/dropdown";
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import { modes, useThemeStore, type Mode } from "@/stores/theme";

// The colour mode as one small button, for a foot whose drawing has no room for the three (ThemeChoice): its icon is
// the mode in use, and it opens the choices upwards, Light, Dark and System, the one in use marked. Every page keeps the
// mode within reach, signed in or not, and this is how a page drawn with one line of grey text at its foot does so
// without a second line.
const theme = useThemeStore();
const { t } = useI18n();

const icons: Record<Mode, string> = { light: "bi-sun", dark: "bi-moon-stars", auto: "bi-circle-half" };
const label = computed(() => t("theme.current", { mode: t(`theme.${theme.mode}`) }));
</script>

<template>
  <div class="dropup-center dropup d-inline-flex">
    <button
      type="button"
      class="btn btn-sm bc-theme-btn"
      data-bs-toggle="dropdown"
      aria-expanded="false"
      :aria-label="label"
      :title="label"
    >
      <i class="bi" :class="icons[theme.mode]" aria-hidden="true"></i>
    </button>
    <ul class="dropdown-menu">
      <li>
        <h6 class="dropdown-header">{{ t("theme.label") }}</h6>
      </li>
      <li v-for="m in modes" :key="m">
        <button
          type="button"
          class="dropdown-item d-flex align-items-center gap-2"
          :class="{ active: theme.mode === m }"
          :aria-current="theme.mode === m ? 'true' : undefined"
          @click="theme.setMode(m)"
        >
          <i class="bi" :class="icons[m]" aria-hidden="true"></i><span>{{ t(`theme.${m}`) }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>
