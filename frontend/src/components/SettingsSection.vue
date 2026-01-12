<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// A section of a settings page: a card with a head (what the section is, and a line about it) and its rows.
withDefaults(defineProps<{ title: string; sub?: string }>(), { sub: "" });
</script>

<template>
  <section class="card mb-4">
    <div class="bc-sec-head">
      <h2>{{ title }}</h2>
      <p v-if="sub">{{ sub }}</p>
    </div>
    <slot />
  </section>
</template>
