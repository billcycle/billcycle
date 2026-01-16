<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// Where something stands, in the brand kit's badge: its word in the slot, in sentence case (the kit sets it in
// capitals, and a screen reader reads the word). A state the kit has a colour for is named by status (paid, due…); any
// other takes a tone, or the kit's muted colour without one.
defineProps<{
  status?: "due" | "overdue" | "paid" | "pending" | "approved" | "declined";
  tone?: "ok" | "warn" | "danger" | "accent";
}>();
</script>

<template>
  <span class="bc-badge" :data-status="status" :data-tone="tone"><slot /></span>
</template>
