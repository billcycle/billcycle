<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseLogo from "@/components/BaseLogo.vue";

// The logo a sheet heads with, over who it is from, as the drawing's sheet has it: the business's own, as the document
// was sent with it (logo, where it is served), drawn as tall as BillCycle's, or BillCycle's while it was sent with
// none. The sheet takes the page's colours, and a dark page would swallow a logo drawn for light grounds, so there it
// stands on a rounded white tile (styles/_paper.scss). The business's logo is named by the business's name.
defineProps<{ logo: string; name: string }>();
</script>

<template>
  <span v-if="logo" class="bc-sheet-logo"><img :src="logo" :alt="name" /></span>
  <BaseLogo v-else />
</template>
