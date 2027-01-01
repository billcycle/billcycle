<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from "vue-router";

// A figure in a tile, as the home page and the reports lay them side by side (.bc-kpis): what it counts, after its
// icon; the figure; a line on what it is made of, which a page may give as its own markup instead (the sub slot), as
// the portal's Card fees gives a link; and a line for each other currency the figure leaves out, as a figure is never
// converted ("+ CA$1,200.00"). The figure stays on one line however narrow the tile, and is red in the danger tone, as
// Overdue's is while anything is, and amber in the warn tone, as a project's time not invoiced yet is. A tile that
// opens the list it counts is a link, the whole tile its target.
withDefaults(
  defineProps<{
    label: string;
    value: string;
    sub?: string;
    icon?: string;
    tone?: "" | "danger" | "warn";
    to?: RouteLocationRaw | null;
    extra?: string[];
  }>(),
  { sub: "", icon: "", tone: "", to: null, extra: () => [] },
);
</script>

<template>
  <component
    :is="to ? RouterLink : 'div'"
    v-bind="to ? { to } : {}"
    class="card h-100"
    :class="{ 'bc-kpi-link text-reset text-decoration-none': to }"
  >
    <div class="bc-kpi" :class="tone">
      <div class="lbl"><i v-if="icon" :class="`bi bi-${icon}`" aria-hidden="true"></i>{{ label }}</div>
      <div class="val">{{ value }}</div>
      <div v-if="sub || $slots.sub" class="sub">
        <slot name="sub">{{ sub }}</slot>
      </div>
      <div v-for="line in extra" :key="line" class="sub">{{ line }}</div>
    </div>
  </component>
</template>
