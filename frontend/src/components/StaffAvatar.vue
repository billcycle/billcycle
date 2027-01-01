<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

// A person, as their initials in a circle: in the account pill, on their profile, on Team and on Roles, a customer's
// contact on the customer's form, each of a customer's people on its People tab, and whose time and timers Time shows,
// a timer running larger (lg). The person signed in is drawn in the accent colour. The name beside it says who it is,
// so the circle is not read out.
const props = withDefaults(defineProps<{ name: string; accent?: boolean; size?: "md" | "lg" | "xl" }>(), {
  accent: false,
  size: "md",
});

// The first letters of the first two words: "Sam Ortiz" is SO. A title before a name, a word that ends in a full stop,
// is not one of them, as drawn: "Dr. Nora Fields" is NF.
const initials = computed(() => {
  const words = props.name.split(/\s+/).filter(Boolean);
  const named = words.length > 1 && words[0]!.endsWith(".") ? words.slice(1) : words;
  return named
    .slice(0, 2)
    .map((word) => [...word][0]!.toUpperCase())
    .join("");
});
</script>

<template>
  <span class="bc-av" :class="{ accent, lg: size === 'lg', 'bc-work-avxl': size === 'xl' }" aria-hidden="true">{{
    initials
  }}</span>
</template>
