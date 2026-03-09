<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { marks } from "@/features/search/marks";

// A name or a number in a result, with what was typed marked in it, in the accent's colour, as the drawing has it.
const props = defineProps<{ text: string; typed: string }>();
const parts = computed(() => marks(props.text, props.typed));
</script>

<template>
  <template v-for="(part, i) in parts" :key="i"
    ><mark v-if="part.marked">{{ part.text }}</mark
    ><template v-else>{{ part.text }}</template></template
  >
</template>
