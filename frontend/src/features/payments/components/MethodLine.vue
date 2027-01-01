<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords, type Way } from "@/features/payments/composables/usePaymentWords";

// How a payment came, as the drawing's method line shows it: the way's mark in its small frame, and the way as a list
// names it ("Check 3134", "Visa ••4242"). The mark is for the eye; the words say it all.
const props = defineProps<{ way: Way }>();
const words = usePaymentWords();
const label = computed(() => words.how(props.way));
</script>

<template>
  <span class="d-inline-flex align-items-center gap-2">
    <BrandMark :way="way" />
    <span class="min-w-0">{{ label }}</span>
  </span>
</template>
