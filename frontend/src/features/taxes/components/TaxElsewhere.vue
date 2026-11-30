<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import type { Elsewhere } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";

// Everywhere else: the row at the foot of the listed places, for everywhere no tax is charged, with where the customers
// there are, by name, how many of them say nowhere, and how many there are in all. It is drawn under the states; with
// other countries listed under those, it is under the countries instead, as what is left of both.
const props = defineProps<{ elsewhere: Elsewhere }>();
const { t } = useI18n();
const words = useTaxWords();

const where = computed(() => {
  const places = props.elsewhere.places.map((p) => words.place(p.country, p.region));
  if (props.elsewhere.no_place > 0) {
    places.push(t("taxes.noPlace", props.elsewhere.no_place));
  }
  return places.length > 0 ? t("taxes.elsewhereIn", { places: words.few(places) }) : t("taxes.elsewhereNone");
});
</script>

<template>
  <tr>
    <td>
      <span class="fw-semibold">{{ t("taxes.elsewhere") }}</span>
      <div class="small text-body-secondary">{{ where }}</div>
    </td>
    <td class="bc-money">{{ t("taxes.noRate") }}</td>
    <td class="d-none d-md-table-cell"><span class="text-body-secondary">—</span></td>
    <td class="bc-money d-none d-md-table-cell">{{ elsewhere.customers }}</td>
    <td></td>
  </tr>
</template>
