<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BarsChart from "@/components/BarsChart.vue";
import type { Figures } from "@/features/home/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { monthName } from "@/utils/dates";

// What each month of this year billed and collected, January to December, the months to come empty, in the business's
// currency: the invoices sent and not void, by the month they are dated, beside what payments brought in, by the day it
// came in, each in the drawing's colour for it. Its Reports button opens Revenue, which adds the same up, for a role
// that may read the reports. While anything is owed, was billed or came in in another currency, which the bars leave
// out, the line under the title says which currency they are in.
const props = defineProps<{ figures: Figures; currency: string; today: string }>();
const { t } = useI18n();
const session = useAdminSessionStore();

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
        <h2>{{ t("home.billed") }}</h2>
        <p class="bc-sub">{{ sub }}</p>
      </div>
      <div v-if="session.can('records.read')" class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-reports', params: { report: 'revenue' } }"
          class="btn btn-outline-secondary btn-sm"
        >
          {{ t("home.reports") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <div class="bc-legend">
        <span><i style="--c: var(--bc-accent-track)"></i>{{ t("home.billedBars") }}</span>
        <span><i style="--c: var(--bc-accent)"></i>{{ t("home.collectedBars") }}</span>
      </div>
      <div class="mt-2">
        <BarsChart
          :series="[
            { name: t('home.billedBars'), values: figures.by_month },
            { name: t('home.collectedBars'), values: figures.collected_by_month },
          ]"
          :labels="labels"
          :currency="currency"
          :label="t('home.billedLabel', { year })"
        />
      </div>
    </div>
  </div>
</template>
