<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

// Nothing here yet, or nothing at this address: the mark's wave drawn flat in a tile, a heading, what happened (the
// default slot), and the way on (the actions slot). The heading is at whichever level the page's outline needs, and is
// drawn the same at every level: the not-found page's is the page's own h1, and a list with nothing in it has one below
// the page's.
const props = withDefaults(defineProps<{ title: string; level?: 1 | 2 | 3 | 4 }>(), { level: 2 });
const heading = computed(() => `h${props.level}`);

// The mark's wave and pulse as the brand kit draws them, without the icon's tile.
const WAVE = "M0 37L9 37L9 22L28 22L28 37L37 37L37 42L23 42L23 27L14 27L14 42L0 42ZM54 37L64 37L64 42L54 42Z";
const PULSE = "M36 22L55 22L55 42L50 42L50 27L41 27L41 42L36 42Z";
</script>

<template>
  <div class="bc-empty">
    <div class="bc-wave-tile">
      <svg viewBox="0 0 64 64" aria-hidden="true">
        <path class="wave" :d="WAVE" />
        <path class="pulse" :d="PULSE" />
      </svg>
    </div>
    <component :is="heading" class="bc-empty-title">{{ title }}</component>
    <p><slot /></p>
    <div v-if="$slots.actions" class="d-flex flex-wrap justify-content-center gap-2">
      <slot name="actions" />
    </div>
  </div>
</template>
