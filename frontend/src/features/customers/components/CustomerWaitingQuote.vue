<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed } from "@/features/quotes/api";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { calendarDay, localDay } from "@/utils/dates";

// The Overview's quote waiting on the customer, as the drawing's card has it: what it is for; its number and what it
// comes to once, then every month, and the deposit it asks for; whether they have viewed it since it was last sent,
// and the last day it is valid; and Open, which opens its page. The page leaves the card out while nothing waits on
// them.
const props = defineProps<{ quote: Listed }>();
const { t } = useI18n();
const words = useQuoteWords();

const q = computed(() => props.quote);
const amounts = computed(() => {
  const once = words.amount(q.value.total, q.value.currency);
  const sums =
    q.value.monthly_total > 0
      ? t("customers.waitingSums", {
          number: q.value.number,
          once,
          monthly: words.amount(q.value.monthly_total, q.value.currency),
        })
      : t("customers.waitingOnce", { number: q.value.number, once });
  return q.value.deposit_percent > 0 ? t("customers.waitingDeposit", { sums, percent: q.value.deposit_percent }) : sums;
});
const seen = computed(() => {
  const until = calendarDay(q.value.valid_until);
  return q.value.viewed_at
    ? t("customers.waitingViewed", { date: calendarDay(localDay(q.value.viewed_at)), until })
    : t("customers.waitingUnseen", { until });
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>
          {{ t("customers.waitingOn") }}
          <StatusBadge status="pending" class="sm ms-1">{{ words.status("pending") }}</StatusBadge>
        </h2>
      </div>
    </div>
    <div class="card-body">
      <div class="d-flex flex-wrap align-items-start gap-3">
        <span class="bc-org" aria-hidden="true"><i class="bi bi-file-earmark-text"></i></span>
        <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
          <div class="fw-semibold">{{ q.title || q.number }}</div>
          <div class="small text-body-secondary">{{ amounts }}</div>
          <div class="small text-body-secondary">{{ seen }}</div>
        </div>
        <RouterLink
          :to="{ name: 'admin-quote', params: { number: q.number } }"
          class="btn btn-sm btn-outline-secondary"
        >
          {{ t("customers.waitingOpen") }}
        </RouterLink>
      </div>
    </div>
  </div>
</template>
