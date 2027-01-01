<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Start } from "@/features/portal-quotes/composables/useQuoteStarts";

// What approving a quote starts, or what it started, as the drawing's list: a line for each, after its icon.
defineProps<{ items: Start[] }>();
</script>

<template>
  <ul class="list-unstyled d-grid gap-2 small mb-0">
    <li v-for="s in items" :key="s.icon + s.text" class="d-flex gap-2">
      <i :class="['bi', `bi-${s.icon}`, 'flex-none', 'mt-1', 'text-primary']" aria-hidden="true"></i
      ><span>{{ s.text }}</span>
    </li>
  </ul>
</template>
