<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

// A page's one large figure, such as what an invoice leaves to pay (.bc-figure), or the same where the page already has
// its one (plain). It is as large as it is drawn wherever it fits, and smaller where it would run past its box: an
// amount in the hundreds of thousands, or one in a language that writes "US$" or "USD" for the "$" of English.
//
// The style sheet divides the box's width by the figure's, which is reckoned here in ems from the widths Unbounded has:
// a digit is as wide as any other, a mark or a space is narrow, and a letter or a currency's sign is wide.
const props = defineProps<{ said: string; plain?: boolean }>();
const ems = computed(() =>
  [...props.said].reduce((all, c) => all + (/\d/.test(c) ? 0.77 : /[\s.,'’]/.test(c) ? 0.27 : 0.9), 0),
);
</script>

<template>
  <div class="bc-figure-box">
    <div :class="plain ? 'bc-figure-plain' : 'bc-figure'" :style="{ '--bc-ems': ems.toFixed(2) }">{{ said }}</div>
  </div>
</template>
