<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { usePaymentWords, type Way } from "@/features/payments/composables/usePaymentWords";

// The small frame beside how a payment came, as the drawing's: a card's brand in its short word ("VISA"), or the way's
// icon. It is for the eye: the words beside it say it all.
const props = defineProps<{ way: Way }>();
const words = usePaymentWords();
const mark = computed(() => words.mark(props.way));
</script>

<template>
  <span class="bc-brand" aria-hidden="true"
    ><template v-if="'text' in mark">{{ mark.text }}</template
    ><i v-else class="bi" :class="`bi-${mark.icon}`"></i
  ></span>
</template>
