<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId } from "vue";
import { useI18n } from "vue-i18n";

import type { OpenedQuote } from "@/features/links/api";
import QuoteStarts from "@/features/portal-quotes/components/QuoteStarts.vue";
import { useQuoteStarts } from "@/features/portal-quotes/composables/useQuoteStarts";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";

// Approving a quote, as the drawing's link box and portal window have it, with the buttons left to whichever holds it:
// what it comes to once and every month, and the deposit approving it sends now; What approving starts; the terms
// approving agrees to, in a box that scrolls, a paragraph to each line of them; the name typed to sign it (name), with
// what is kept beside it; and the box that says they approve it and accept the terms (agreed).
//
// refused is the field the server refused, "name" or "agreed", with what it said (said), shown under it.
const name = defineModel<string>("name", { required: true });
const agreed = defineModel<boolean>("agreed", { required: true });
const props = defineProps<{ quote: OpenedQuote; refused?: string; said?: string }>();
const { t } = useI18n();
const words = useQuoteWords();
const { starts } = useQuoteStarts();
const ids = { name: useId(), agree: useId(), refusedName: useId(), refusedAgree: useId() };

const q = computed(() => props.quote);
const amount = (minor: number): string => words.amount(minor, q.value.currency);
const deposit = computed(() => q.value.one_time_as === "deposit" && q.value.deposit > 0);
const paragraphs = computed(() =>
  q.value.terms
    .split(/\n+/)
    .map((p) => p.trim())
    .filter(Boolean),
);
</script>

<template>
  <div class="bc-row-line">
    <span class="text-body-secondary">{{ t("quoteAnswer.onceTotal") }}</span>
    <span class="text-end"
      ><span class="bc-money">{{ amount(q.total) }}</span></span
    >
  </div>
  <div v-if="q.monthly_total > 0" class="bc-row-line">
    <span class="text-body-secondary">{{ t("quoteAnswer.everyMonth") }}</span>
    <span class="text-end"
      ><span class="bc-money">{{ amount(q.monthly_total) }}</span></span
    >
  </div>
  <div v-if="deposit" class="bc-row-line">
    <span class="text-body-secondary">{{ t("quoteAnswer.depositNow", { percent: q.deposit_percent }) }}</span>
    <span class="text-end"
      ><span class="bc-money">{{ amount(q.deposit) }}</span></span
    >
  </div>
  <h3 class="h6 mt-3 mb-2">{{ t("quoteAnswer.starts") }}</h3>
  <QuoteStarts :items="starts(q)" />
  <h3 class="h6 mt-3 mb-2">{{ t("quoteAnswer.terms") }}</h3>
  <div
    class="border rounded-3 p-3 small bg-body-tertiary overflow-auto"
    style="max-height: 132px"
    tabindex="0"
    role="region"
    :aria-label="t('quoteAnswer.terms')"
    data-test="terms"
  >
    <p v-for="(p, i) in paragraphs" :key="i" :class="i < paragraphs.length - 1 ? 'mb-2' : 'mb-0'">{{ p }}</p>
  </div>
  <div class="mt-3 mb-2">
    <label class="form-label" :for="ids.name">{{ t("quoteAnswer.sign") }}</label>
    <input
      :id="ids.name"
      v-model="name"
      class="form-control"
      :class="{ 'is-invalid': refused === 'name' }"
      type="text"
      autocomplete="name"
      maxlength="255"
      :aria-label="t('quoteAnswer.signName')"
      :aria-describedby="refused === 'name' ? ids.refusedName : undefined"
    />
    <div v-if="refused === 'name'" :id="ids.refusedName" class="invalid-feedback">{{ said }}</div>
    <div class="form-text">{{ t("quoteAnswer.signHelp") }}</div>
  </div>
  <div class="form-check">
    <input
      :id="ids.agree"
      v-model="agreed"
      class="form-check-input"
      :class="{ 'is-invalid': refused === 'agreed' }"
      type="checkbox"
      :aria-describedby="refused === 'agreed' ? ids.refusedAgree : undefined"
    />
    <label class="form-check-label" :for="ids.agree">{{ t("quoteAnswer.agree") }}</label>
    <div v-if="refused === 'agreed'" :id="ids.refusedAgree" class="invalid-feedback">{{ said }}</div>
  </div>
</template>
