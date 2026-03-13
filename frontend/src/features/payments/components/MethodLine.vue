<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";

// How a payment came, as the drawing's method line shows it: the way's mark in its small frame, and the way as a list
// names it ("Check 3134"). The mark is for the eye; the words say it all.
const props = defineProps<{ method: string; reference: string }>();
const words = usePaymentWords();
const label = computed(() => words.method(props.method, props.reference));
</script>

<template>
  <span class="d-inline-flex align-items-center gap-2">
    <span class="bc-brand" aria-hidden="true"><i class="bi" :class="`bi-${words.icon(method)}`"></i></span>
    <span class="min-w-0">{{ label }}</span>
  </span>
</template>
