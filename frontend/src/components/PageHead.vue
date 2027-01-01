<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The head of a page: its title, a line on what it is, and what can be done from it. A section of a page in sections
// (a settings section, beside the sections down the side) has a head of its own, one level down and smaller. A page
// whose title is more than words, as a customer's has their tile beside their name, draws it in the title slot; one
// whose line under it is, as a draft invoice's has a link to its customer, in the sub slot.
withDefaults(defineProps<{ title: string; sub?: string; section?: boolean }>(), { sub: "", section: false });
</script>

<template>
  <div class="bc-head" :class="{ 'mb-3': section }">
    <div class="min-w-0">
      <h2 v-if="section" class="h4 mb-0">{{ title }}</h2>
      <h1 v-else>
        <slot name="title">{{ title }}</slot>
      </h1>
      <p v-if="sub || $slots.sub" class="bc-sub">
        <slot name="sub">{{ sub }}</slot>
      </p>
    </div>
    <div v-if="$slots.actions" class="bc-acts"><slot name="actions" /></div>
  </div>
</template>
