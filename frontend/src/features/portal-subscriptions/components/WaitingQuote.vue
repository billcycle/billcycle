<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Waiting } from "@/features/portal-subscriptions/api";
import { usePortalSubscriptionWords } from "@/features/portal-subscriptions/composables/usePortalSubscriptionWords";

// A quote waiting on the customer that approving would add to one of their subscriptions, as the drawing's notice
// under the subscription says it: what it adds a month, what the subscription then comes to, and Review the quote,
// which opens it in the portal.
const props = defineProps<{
  quote: Waiting;
  // What each invoice of the subscription bills before tax now, in minor units of currency: it bills every month.
  amount: number;
  currency: string;
}>();
const { t } = useI18n();
const words = usePortalSubscriptionWords();
const money = (minor: number): string => words.amount(minor, props.currency);
</script>

<template>
  <div class="alert alert-info d-flex gap-2 align-items-start bc-alert-acts mb-0" role="status" data-test="waiting">
    <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
    <I18nT keypath="portalSubscriptions.waiting" tag="div" class="flex-grow-1 min-w-0" scope="global">
      <template #number
        ><b class="text-nowrap">{{ quote.number }}</b></template
      >
      <template #monthly>{{ money(quote.monthly) }}</template>
      <template #total>{{ money(amount + quote.monthly) }}</template>
    </I18nT>
    <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <RouterLink
        :to="{ name: 'portal-quote', params: { number: quote.number } }"
        role="button"
        class="btn btn-outline-secondary btn-sm"
        >{{ t("portalSubscriptions.reviewQuote") }}</RouterLink
      >
    </div>
  </div>
</template>
