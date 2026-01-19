<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// A figure in a tile, as the home page and the reports lay them side by side (.bc-kpis): what it counts, the figure,
// and a line on what it is made of. The figure stays on one line however narrow the tile.
withDefaults(defineProps<{ label: string; value: string; sub?: string }>(), { sub: "" });
</script>

<template>
  <div class="card h-100">
    <div class="bc-kpi">
      <div class="lbl">{{ label }}</div>
      <div class="val">{{ value }}</div>
      <div v-if="sub" class="sub">{{ sub }}</div>
    </div>
  </div>
</template>
