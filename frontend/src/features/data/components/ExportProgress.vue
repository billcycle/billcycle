<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import type { Export } from "@/features/data/api";
import { left, percent } from "@/features/data/steps";

// An export as it is made in the background, as the drawing's Exporting has it: a bar, and under it how far the making
// has come, how long it has to go, and how long the export is kept. Until the server has counted what there is to do,
// the bar is drawn full and moving, with no value. How long is left is worked out here, as an import's run works it out
// (RunProgress): from how fast the making went since it was first seen counting, said once that is known.
const props = defineProps<{ made: Export }>();
const { t } = useI18n();

// The speed is measured from the first answer that counts, for each export: one watcher sees both what changed and
// whether it began counting, so that which of two would see it first does not matter.
const p = computed(() => props.made.progress);
const counting = computed(() => p.value.total > 0);
const since = ref<{ at: number; done: number } | null>(null);
const now = ref(Date.now());
watch(
  () => [props.made.id, p.value.done, counting.value] as const,
  ([id, done, counts], was) => {
    now.value = Date.now();
    if (!was || id !== was[0] || counts !== was[2]) {
      since.value = null;
    }
    if (counts && !since.value) {
      since.value = { at: now.value, done };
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
  if (!counting.value) {
    return t("exports.makingStarting");
  }
  return togo.value
    ? t("exports.makingLeft", { percent: value.value, left: togo.value })
    : t("exports.makingIt", { percent: value.value });
});
</script>

<template>
  <div
    class="progress"
    role="progressbar"
    :aria-label="t('exports.making')"
    :aria-valuenow="counting ? value : undefined"
    aria-valuemin="0"
    aria-valuemax="100"
    style="height: 8px"
  >
    <div
      class="progress-bar"
      :class="{ 'progress-bar-striped progress-bar-animated': !counting }"
      :style="{ width: `${counting ? value : 100}%` }"
    ></div>
  </div>
  <div class="small text-body-secondary mt-2" role="status" data-test="export-line">{{ line }}</div>
</template>
