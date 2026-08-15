<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Figures } from "@/features/home/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";

// What the open invoices come to by how long past their due date they are, in the business's currency: a bar of the
// five parts side by side, each as wide as its share, then a line for each, with what it comes to and how many. The
// colours run from the accent, for what is not yet due, through amber to red and darker, as the drawing's do. The bar
// is one picture to a screen reader, as the lines say the same in words. The Aging report button opens the report that
// adds up the same spans invoice by invoice and customer by customer, for a role that may read the reports.
const props = defineProps<{ figures: Figures; currency: string }>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();

const AGES = ["notDue", "days30", "days60", "days90", "over90"] as const;
const COLOURS = [
  "var(--bc-accent)",
  "var(--bc-warn)",
  "color-mix(in srgb, var(--bc-warn) 45%, var(--bc-danger))",
  "var(--bc-danger)",
  "color-mix(in srgb, var(--bc-danger) 70%, var(--bc-fg))",
];

const say = (minor: number): string => money(minor, props.currency, locale.value);
const ages = computed(() =>
  props.figures.aging.map((sum, i) => ({
    key: AGES[i]!,
    label: t(`home.ages.${AGES[i]}`),
    colour: COLOURS[i]!,
    total: sum.total,
    amount: say(sum.total),
    count: sum.count,
  })),
);
const sub = computed(() => {
  const words = t("home.agingSub", {
    amount: say(props.figures.outstanding.total),
    invoices: t("home.invoices", props.figures.outstanding.count),
  });
  return props.figures.others.length > 0
    ? `${words} · ${t("home.inCurrency", { currency: t(`currencies.${props.currency}`, 2) })}`
    : words;
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("home.aging") }}</h2>
        <p class="bc-sub">{{ sub }}</p>
      </div>
      <div v-if="session.can('records.read')" class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-reports', params: { report: 'aging' } }"
          class="btn btn-outline-secondary btn-sm"
        >
          {{ t("home.agingReport") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <div class="bc-stackbar mb-3" role="img" :aria-label="t('home.aging')">
        <template v-for="age in ages" :key="age.key">
          <span
            v-if="age.total > 0"
            :style="{ flex: `${age.total} 1 0`, '--c': age.colour }"
            :title="t('home.ageTitle', { age: age.label, amount: age.amount })"
          ></span>
        </template>
      </div>
      <div v-for="age in ages" :key="age.key" class="bc-row-line">
        <span class="d-inline-flex align-items-center gap-2">
          <i class="bc-dot" :style="{ '--bc-tone': age.colour }"></i>{{ age.label }}
        </span>
        <span class="bc-money">
          {{ age.amount }} <span class="text-body-secondary small">· {{ age.count }}</span>
        </span>
      </div>
    </div>
  </div>
</template>
