<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import BarsChart from "@/components/BarsChart.vue";
import type { Figures } from "@/features/home/api";
import { monthName } from "@/utils/dates";

// What each month of this year billed, January to December, the months to come empty: the invoices sent and not void,
// by the month they are dated, in the business's currency. The drawing's card is billed against collected; until
// payments are taken it is billed alone, its bars in the drawing's colour for billed, and its Reports button waits for
// the reports. While anything is owed or was billed in another currency, which the bars leave out, the line under the
// title says which currency they are in.
const props = defineProps<{ figures: Figures; currency: string; today: string }>();
const { t } = useI18n();

const year = computed(() => props.today.slice(0, 4));
const labels = computed(() =>
  Array.from({ length: 12 }, (_, k) => monthName(`${year.value}-${String(k + 1).padStart(2, "0")}-01`, "short")),
);
const sub = computed(() => {
  const words = t("home.byMonth", { year: year.value, month: monthName(props.today) });
  return props.figures.others.length > 0
    ? `${words} · ${t("home.inCurrency", { currency: t(`currencies.${props.currency}`, 2) })}`
    : words;
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("home.billedCard") }}</h2>
        <p class="bc-sub">{{ sub }}</p>
      </div>
    </div>
    <div class="card-body">
      <div class="bc-legend">
        <span><i style="--c: var(--bc-accent-track)"></i>{{ t("home.billedCard") }}</span>
      </div>
      <div class="mt-2">
        <BarsChart
          :values="figures.by_month"
          :labels="labels"
          :name="t('home.billedCard')"
          :currency="currency"
          :label="t('home.billedLabel', { year })"
        />
      </div>
    </div>
  </div>
</template>
