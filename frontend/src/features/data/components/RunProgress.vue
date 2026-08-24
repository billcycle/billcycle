<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import type { Import } from "@/features/data/api";
import { left, percent } from "@/features/data/steps";

// A run of an import as it goes on in the background, as the drawing has the export's: a bar, and under it how far it
// has come and how long it has to go. Reading the file, and the dry run and the import until they write, say no
// percentage, as the server counts only what is written; a run that waits for another says so. How long is left is
// worked out here, from how fast the writing went since it was first seen, and said once that is known.
const props = defineProps<{ imp: Import }>();
const { t } = useI18n();

type Run = "reading" | "waits" | "dryRun" | "importing" | "undoing";
const run = computed<Run>(() => {
  switch (props.imp.status) {
    case "counting":
      return "reading";
    case "dry_running":
      return "dryRun";
    case "importing":
      return "importing";
    case "undoing":
      return "undoing";
    default:
      return "waits";
  }
});

// Counting: the writing (or the undoing) has begun once how much it writes is known, and the speed is measured from the
// first answer that says so. Until then the bar is drawn full and moving, with no value, as it says only that the run
// goes on.
const p = computed(() => props.imp.progress);
const counting = computed(() => (p.value.phase === "writing" || p.value.phase === "undoing") && p.value.total > 0);
const since = ref<{ at: number; done: number } | null>(null);
watch(
  () => [run.value, counting.value] as const,
  () => {
    since.value = null;
  },
);
const now = ref(Date.now());
watch(
  () => p.value.done,
  () => {
    now.value = Date.now();
    if (counting.value && !since.value) {
      since.value = { at: now.value, done: p.value.done };
    }
  },
  { immediate: true },
);

const value = computed(() => (counting.value ? percent(p.value.done, p.value.total) : 0));
const togo = computed(() => {
  const l = since.value ? left(since.value, p.value.done, p.value.total, now.value) : null;
  return l ? t(`imports.running.${l.unit}Left`, { n: l.n }, l.n) : "";
});
const line = computed(() => {
  if (run.value === "reading" || run.value === "waits") {
    return t(`imports.running.${run.value}`);
  }
  if (!counting.value) {
    return t(`imports.running.${run.value}Starting`);
  }
  return togo.value
    ? t(`imports.running.${run.value}Left`, { percent: value.value, left: togo.value })
    : t(`imports.running.${run.value}`, { percent: value.value });
});
</script>

<template>
  <div
    class="progress"
    role="progressbar"
    :aria-label="t(`imports.running.labels.${run}`)"
    :aria-valuenow="counting || run === 'waits' ? value : undefined"
    aria-valuemin="0"
    aria-valuemax="100"
    style="height: 8px"
  >
    <div
      class="progress-bar"
      :class="{ 'progress-bar-striped progress-bar-animated': !counting && run !== 'waits' }"
      :style="{ width: `${!counting && run !== 'waits' ? 100 : value}%` }"
    ></div>
  </div>
  <div class="small text-body-secondary mt-2" role="status" data-test="run-line">{{ line }}</div>
</template>
