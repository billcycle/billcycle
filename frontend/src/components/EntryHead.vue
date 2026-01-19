<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The head of a card in the bare shell that says how things stand rather than asking for anything, as getting in and the
// system pages draw it: a mark in a circle, in its tone, over the title.
defineProps<{ icon: string; tone: "warning" | "success" | "danger"; title: string }>();
</script>

<template>
  <div class="text-center mb-4">
    <span
      class="d-inline-flex align-items-center justify-content-center rounded-circle fs-1 mb-3 bc-entry-icon"
      :class="`bg-${tone}-subtle text-${tone}-emphasis`"
    >
      <i class="bi" :class="`bi-${icon}`" aria-hidden="true"></i>
    </span>
    <h1 class="h2 mb-1">{{ title }}</h1>
  </div>
</template>
