<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

// A customer, or any business, as the mark's tile with its initials in it: beside its name in a list, and larger at the
// head of its own page. The name beside it says who it is, so the tile is not read out.
const props = withDefaults(defineProps<{ name: string; size?: "md" | "lg" }>(), { size: "md" });

// The first letters of the first two words that start with a capital, as a business writes its name: "Harbor & Pine
// Dental" is HP, and "3M Company" is C. A name written all in small letters, or in a script with no capitals, takes the
// first letters of its first two words instead.
const initials = computed(() => {
  const words = props.name.split(/\s+/).filter((w) => /\p{L}|\p{N}/u.test(w));
  const capitals = words.filter((w) => /^\p{Lu}/u.test(w));
  return (capitals.length > 0 ? capitals : words)
    .slice(0, 2)
    .map((w) => [...w][0]!.toUpperCase())
    .join("");
});
</script>

<template>
  <span class="bc-org" :class="{ lg: size === 'lg' }" aria-hidden="true">{{ initials }}</span>
</template>
