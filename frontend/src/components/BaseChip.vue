<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// A tag that is not a status: a role, "Local account", "You are here". It is Bootstrap's subtle badge, in a tone, with
// an icon before its words when it has one.
withDefaults(
  defineProps<{ tone?: "primary" | "secondary" | "success" | "warning" | "danger" | "info"; icon?: string }>(),
  { tone: "secondary", icon: "" },
);
</script>

<template>
  <span
    class="badge rounded-pill fw-semibold border"
    :class="[`bg-${tone}-subtle`, `text-${tone}-emphasis`, `border-${tone}-subtle`]"
  >
    <template v-if="icon"><i class="bi" :class="`bi-${icon}`" aria-hidden="true"></i>&nbsp;</template>
    <slot />
  </span>
</template>
