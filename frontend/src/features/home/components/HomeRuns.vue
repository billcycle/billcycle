<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Day } from "@/features/home/api";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// Next runs, as the drawing lists them: the next days subscriptions run on, the soonest first, each with its day of the
// month in a tile, the day, and how many invoices its runs make, what those come to before tax, each currency apart,
// and how many of them autopay charges, or that they are sent to pay when it charges none. A paused subscription's
// runs are among them from the day it runs again. Subscriptions opens the list.
defineProps<{ runs: Day[] }>();
const { t, locale } = useI18n();

function line(d: Day): string {
  return t("home.runLine", {
    invoices: t("home.invoices", d.count),
    amounts: d.amounts.map((a) => money(a.amount, a.currency, locale.value)).join(" + "),
    how: d.charged > 0 ? t("home.chargedAutomatically", { n: d.charged }) : t("home.sentToPay"),
  });
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("home.runs") }}</h2>
        <p class="bc-sub">{{ t("home.runsSub") }}</p>
      </div>
      <div class="bc-acts">
        <RouterLink :to="{ name: 'admin-subscriptions' }" class="btn btn-outline-secondary btn-sm">
          {{ t("home.subscriptions") }}
        </RouterLink>
      </div>
    </div>
    <ul class="list-group list-group-flush">
      <li v-for="d in runs" :key="d.on" class="list-group-item d-flex align-items-center gap-3">
        <span class="bc-org" style="width: 44px" aria-hidden="true">{{ Number(d.on.slice(8, 10)) }}</span>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ calendarDay(d.on) }}</div>
          <div class="small text-body-secondary">{{ line(d) }}</div>
        </div>
      </li>
    </ul>
  </div>
</template>
