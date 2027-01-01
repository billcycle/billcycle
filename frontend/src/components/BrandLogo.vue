<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseLogo from "@/components/BaseLogo.vue";
import { useBusinessStore } from "@/stores/business";

// The logo at the top of the site's pages: the business's own once it has one, 28 pixels tall, and BillCycle's until
// then, large as the bare pages draw it over their card. On a dark page the business's light version stands in for its
// logo; without one, the logo sits on a rounded white tile (styles/_shell.scss). Admin's page wears BillCycle's look
// always (stores/business). The business's logo is named by the business's name.
withDefaults(defineProps<{ large?: boolean }>(), { large: false });
const business = useBusinessStore();
</script>

<template>
  <span v-if="business.own" class="bc-own-logo" :class="{ tiled: !business.own.logo_dark }">
    <img :src="business.own.logo" class="for-light" :alt="business.facts?.name" />
    <img v-if="business.own.logo_dark" :src="business.own.logo_dark" class="for-dark" :alt="business.facts?.name" />
  </span>
  <BaseLogo v-else :class="{ lg: large }" />
</template>
