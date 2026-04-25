<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { paragraphs } from "@/features/portal-autopay/composables/useAutopayWords";

// The words of an autopay agreement, as the drawing's boxes set them: the first paragraph, what the customer lets the
// business do, as it is, and each after it (the card fee, in the words BillCycle writes) a line under it, quieter.
const props = defineProps<{ words: string }>();
const said = computed(() => paragraphs(props.words));
</script>

<template>
  <div v-for="(p, i) in said" :key="i" :class="{ 'text-body-secondary mt-1': i > 0 }">{{ p }}</div>
</template>
