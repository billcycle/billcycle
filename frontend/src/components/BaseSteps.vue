<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

// Steps through a task, in order, as setup draws them: each one done with a tick, the one now marked, and those to come
// numbered. now is the index of the one now, and the number of steps once all are done. The tick and the colour say
// which is which only to the eye, so a step done says so in words too, and the one now is the list's current step.
defineProps<{ steps: string[]; now: number }>();
const { t } = useI18n();
</script>

<template>
  <ol class="bc-steps">
    <li
      v-for="(step, i) in steps"
      :key="step"
      :class="{ done: i < now, now: i === now }"
      :aria-current="i === now ? 'step' : undefined"
    >
      <span class="n" aria-hidden="true">
        <i v-if="i < now" class="bi bi-check-lg"></i>
        <template v-else>{{ i + 1 }}</template>
      </span>
      <span>
        {{ step }}<span v-if="i < now" class="visually-hidden">{{ t("steps.done") }}</span>
      </span>
    </li>
  </ol>
</template>
