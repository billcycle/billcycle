<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

// The hours used of a budget, in Bootstrap's progress bar, as the drawings draw it under a project in a list, on a
// customer's Projects tab and in a fixed price's Budget card: as far across as the share used, all the way once it is
// all used, and in the warning colour once more than the budget has been logged. height is the bar's, in pixels.
const props = withDefaults(defineProps<{ logged: number; budget: number; height?: number }>(), { height: 8 });
const { t } = useI18n();

const pct = computed(() => Math.min(100, (props.logged / props.budget) * 100));
</script>

<template>
  <div
    class="progress"
    role="progressbar"
    :aria-label="t('projects.budgetUsed')"
    :aria-valuenow="Math.round(pct)"
    aria-valuemin="0"
    aria-valuemax="100"
    :style="{ height: `${height}px` }"
  >
    <div class="progress-bar" :class="{ 'bg-warning': logged > budget }" :style="{ width: `${pct}%` }"></div>
  </div>
</template>
