<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The portal's notice, as the drawing's band draws it under the bar: the megaphone, then the words. text is what it
// says; empty, there is no band. The portal's frame and the bare pages show the one GET /business says is in force
// (stores/business.ts), and Settings › Customer portal shows the one being written, as customers will see it
// (preview), which is not announced as it is typed.
defineProps<{ text: string; preview?: boolean }>();
</script>

<template>
  <div v-if="text" class="bc-notice" :role="preview ? undefined : 'status'">
    <div class="bc-wrap">
      <i class="bi bi-megaphone" aria-hidden="true"></i>
      <span>{{ text }}</span>
    </div>
  </div>
</template>
