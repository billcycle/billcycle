<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import { languageName, LANGUAGES } from "@/i18n/languages";
import { useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";

// The language the site's pages are read in, chosen at their foot: one of those the business offers its customers
// (Settings › General), each by its own name, with the one the page is in, which may be one no longer offered, as a
// customer's own can be. Choosing one reads the site in it in this browser from then on (stores/language.ts). Where
// there is nothing to choose, as where one language alone is offered, there is no select; nor on admin's page, which
// goes by each member of staff's own. A foot with no room for the word names the select by it alone (quiet).
withDefaults(defineProps<{ quiet?: boolean }>(), { quiet: false });
const business = useBusinessStore();
const reading = useLanguageStore();
const { t } = useI18n();

const choices = computed(() => {
  const offered = business.facts?.languages ?? [];
  return Object.keys(LANGUAGES).filter((code) => code === reading.language || offered.includes(code));
});
const shown = computed(() => reading.choosable && choices.value.length > 1);

function choose(event: Event): void {
  void reading.choose((event.target as HTMLSelectElement).value);
}
</script>

<template>
  <label v-if="shown" class="d-inline-flex align-items-center gap-2">
    <span :class="{ 'visually-hidden': quiet }">{{ t("language.label") }}</span>
    <select class="form-select form-select-sm w-auto" :value="reading.language" @change="choose">
      <option v-for="code in choices" :key="code" :value="code" :lang="code">{{ languageName(code) }}</option>
    </select>
  </label>
</template>
