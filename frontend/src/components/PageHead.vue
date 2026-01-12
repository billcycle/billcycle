<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The head of a page: its title, a line on what it is, and what can be done from it. A section of a page in sections
// (a settings section, beside the sections down the side) has a head of its own, one level down and smaller.
withDefaults(defineProps<{ title: string; sub?: string; section?: boolean }>(), { sub: "", section: false });
</script>

<template>
  <div class="bc-head" :class="{ 'mb-3': section }">
    <div class="min-w-0">
      <h2 v-if="section" class="h4 mb-0">{{ title }}</h2>
      <h1 v-else>{{ title }}</h1>
      <p v-if="sub" class="bc-sub">{{ sub }}</p>
    </div>
    <div v-if="$slots.actions" class="bc-acts"><slot name="actions" /></div>
  </div>
</template>
