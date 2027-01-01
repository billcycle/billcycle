<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

// A section of a settings page: a card with a head (what the section is, and a line about it) and its rows. A section
// whose line is more than words, as one that leads to the page its days are set on, draws it in the sub slot. A section
// whose every setting asks for the password again says so once, beside its title (recent), rather than on each row.
withDefaults(defineProps<{ title: string; sub?: string; recent?: boolean }>(), { sub: "", recent: false });
const { t } = useI18n();
</script>

<template>
  <section class="card mb-4">
    <div class="bc-sec-head">
      <h2 v-if="recent">
        {{ title }}
        <span class="bc-recent"><i class="bi bi-shield-lock" aria-hidden="true"></i>{{ t("settings.recent") }}</span>
      </h2>
      <h2 v-else>{{ title }}</h2>
      <p v-if="sub || $slots.sub">
        <slot name="sub">{{ sub }}</slot>
      </p>
    </div>
    <slot />
  </section>
</template>
