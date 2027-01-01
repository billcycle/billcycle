<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

// Bars across, one a row, as the drawing lays out what a week's time went on: the row's name, its bar, and the figure
// it stands for, the longest bar as wide as the track and the others as long as their share of it. A bar is in the
// colour given, a CSS colour such as var(--bc-accent), or the accent's when none is. A row's name may have an icon
// before it, as Reports marks each way customers paid by its own. The track names its row and its figure when it is
// pointed at; a screen reader reads the name and the figure beside it, and the bar and the icon are left unread.
export interface HBar {
  label: string;
  value: number;
  shown: string;
  color?: string;
  icon?: string;
}
const props = defineProps<{ rows: HBar[] }>();

const widest = computed(() => Math.max(1, ...props.rows.map((r) => r.value)));
const width = (r: HBar): string => `${((Math.max(0, r.value) / widest.value) * 100).toFixed(1)}%`;
</script>

<template>
  <div class="bc-bars">
    <div v-for="(r, i) in rows" :key="i" class="bc-bar-row">
      <span class="text-truncate"
        ><template v-if="r.icon"><i :class="`bi bi-${r.icon}`" aria-hidden="true"></i>{{ " " }}</template
        >{{ r.label }}</span
      >
      <div class="bc-bar-track" :title="`${r.label}: ${r.shown}`" aria-hidden="true">
        <div class="bc-bar-fill" :style="{ width: width(r), '--c': r.color }"></div>
      </div>
      <span class="bc-money text-end">{{ r.shown }}</span>
    </div>
  </div>
</template>
