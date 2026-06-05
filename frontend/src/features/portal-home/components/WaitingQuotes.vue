<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { PortalQuote } from "@/features/portal-quotes/api";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { calendarDay } from "@/utils/dates";

// The overview's Waiting for you, as drawn: how many quotes wait for the customer's answer, and each by what it is for,
// over its number, what it comes to once and every month, and the last day it is valid, with Review, which opens it.
defineProps<{ quotes: PortalQuote[] }>();
const { t } = useI18n();
const words = useQuoteWords();

// Under a waiting quote's title: "QUO-2026-0090 · $9,138.95 once, then $390.00 a month · valid until Dec 30".
function line(q: PortalQuote): string {
  const said = { number: q.number, once: words.amount(q.total, q.currency), date: calendarDay(q.valid_until) };
  return q.monthly_total > 0
    ? t("portalHome.waitingLine", { ...said, monthly: words.amount(q.monthly_total, q.currency) })
    : t("portalHome.waitingLineOnce", said);
}
</script>

<template>
  <div class="card" data-test="waiting">
    <div class="card-header">
      <div class="min-w-0">
        <h2>
          {{ t("portalHome.waiting") }}
          <span class="badge rounded-pill text-bg-primary ms-1">{{ quotes.length }}</span>
        </h2>
      </div>
    </div>
    <div class="card-body">
      <div
        v-for="(q, i) in quotes"
        :key="q.number"
        class="d-flex flex-wrap align-items-start gap-3"
        :class="{ 'border-top pt-3 mt-3': i > 0 }"
      >
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ q.title || q.number }}</div>
          <div class="small text-body-secondary">{{ line(q) }}</div>
        </div>
        <RouterLink :to="{ name: 'portal-quote', params: { number: q.number } }" class="btn btn-primary btn-sm"
          >{{ t("portalHome.review") }}<span class="visually-hidden">{{ " " + q.number }}</span></RouterLink
        >
      </div>
    </div>
  </div>
</template>
