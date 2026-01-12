<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import type { RuleState } from "@/features/signin/composables/usePasswordRules";

// A new password's strength, as a meter and a word, and the rules it must meet, ticked off as it is typed
// (usePasswordRules): met, not known yet, or broken. Each rule says which it is by its words as well as by its mark and
// colour, and a change to them is read out.
defineProps<{
  rules: { words: string; state: RuleState }[];
  meter: { value: number; tone: string; word: string };
}>();
const { t } = useI18n();

const marks: Record<RuleState, string> = { 1: "bi-check-circle-fill", 0: "bi-circle", [-1]: "bi-x-circle-fill" };
const tones: Record<RuleState, string> = { 1: "text-success", 0: "text-body-secondary", [-1]: "text-danger" };
</script>

<template>
  <div class="d-flex align-items-center gap-2 mb-2">
    <div
      class="progress flex-grow-1 bc-meter"
      role="progressbar"
      :aria-label="t('firstPassword.strength')"
      :aria-valuenow="meter.value"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuetext="meter.word || undefined"
    >
      <div class="progress-bar" :class="`bg-${meter.tone}`" :style="{ width: `${meter.value}%` }"></div>
    </div>
    <span class="small fw-semibold" :class="`text-${meter.tone}-emphasis`">{{ meter.word }}</span>
  </div>
  <ul class="list-unstyled small d-grid gap-1 mb-3" aria-live="polite">
    <li v-for="(rule, i) in rules" :key="i" class="d-flex align-items-center gap-2" :class="tones[rule.state]">
      <i class="bi" :class="marks[rule.state]" aria-hidden="true"></i><span>{{ rule.words }}</span>
    </li>
  </ul>
</template>
