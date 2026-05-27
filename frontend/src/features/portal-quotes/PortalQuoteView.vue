<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getQuote, quotePDF } from "@/features/portal-quotes/api";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { calendarDay, dayAndYear, fromToday, longDay } from "@/utils/dates";

// One of the customer's quotes in the portal, as the drawing's portal-quote has it in layout B: back to Quotes; the
// number with where it stands, what it is for and when it was sent; a box across the top with what it comes to once
// and then every month, the last day it can be approved, and Download PDF; and the quote as it was last sent, as its
// PDF prints. Approving, declining, the deposit and what approving starts join as they are built.
//
// A quote that ran out says so in the box, in the words its link uses: when it was valid until, that it can no longer
// be approved, and Ask for a new quote, an email to the business's address with the quote's number in its subject.
//
// A number that is not one of the customer's quotes is the not-found page, at the address asked for.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useQuoteWords();

const number = computed(() => String(route.params.number ?? ""));

const quote = useLoad(async () => {
  try {
    return await getQuote(number.value);
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    await router.replace({
      name: "not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });
    return null;
  }
});
const q = computed(() => quote.data.value);

watch(
  number,
  (now) => {
    if (now) {
      void quote.load();
    }
  },
  { immediate: true },
);

usePageTitle(() => (q.value ? t("portalQuote.title", { number: q.value.number }) : ""));

const sub = computed(() => {
  const v = q.value;
  if (!v) {
    return "";
  }
  const day = dayAndYear(v.sent_on);
  return v.title ? t("portalQuote.sub", { title: v.title, day }) : t("portalQuote.subUntitled", { day });
});

const amount = (minor: number): string => words.amount(minor, q.value?.currency ?? "USD");
const monthlyLine = computed(() =>
  q.value && q.value.monthly_total > 0
    ? t("portalQuote.thenMonthly", { amount: amount(q.value.monthly_total) })
    : t("portalQuote.nothingMonthly"),
);
const when = computed(() => (q.value ? fromToday(q.value.valid_until, q.value.today) : ""));
// Ask for a new quote: an email to the business, about this quote, by its number.
const ask = computed(() => {
  const v = q.value;
  if (!v?.sent_as.business.email) {
    return "";
  }
  const subject = encodeURIComponent(t("portalQuote.askSubject", { number: v.number }));
  return `mailto:${v.sent_as.business.email}?subject=${subject}`;
});
</script>

<template>
  <div class="mb-2">
    <RouterLink
      :to="{ name: 'portal-quotes' }"
      class="small fw-semibold link-secondary text-decoration-none d-inline-flex align-items-center gap-1"
    >
      <i class="bi bi-arrow-left" aria-hidden="true"></i>{{ t("portalQuote.back") }}
    </RouterLink>
  </div>
  <div v-if="quote.error.value" class="alert alert-danger" role="alert">{{ quote.error.value }}</div>
  <template v-if="q">
    <PageHead :title="q.number" :sub="sub">
      <template #title>
        <span class="text-nowrap">{{ q.number }}</span>
        <StatusBadge :status="words.stamp(q.status)">{{ words.status(q.status) }}</StatusBadge>
      </template>
    </PageHead>
    <div class="vstack gap-4">
      <div class="card">
        <div class="card-body">
          <div class="row g-4 align-items-center">
            <template v-if="q.status === 'expired'">
              <div class="col-md-4">
                <div class="bc-label">{{ t("portalQuote.expired") }}</div>
                <div class="bc-figure-plain">{{ amount(q.total) }}</div>
                <p class="small text-danger fw-semibold mt-1 mb-0">
                  {{ t("portalQuote.ranOut", { date: longDay(q.valid_until), when }) }}
                </p>
              </div>
              <div class="col-md-5 order-2 order-md-1">
                <p class="small text-body-secondary mb-0">
                  {{ t("portalQuote.ranOutWhy", { business: q.sent_as.business.name }) }}
                </p>
              </div>
            </template>
            <template v-else>
              <div class="col-md-4">
                <div class="bc-label">{{ t("portalQuote.onceTotal") }}</div>
                <div class="bc-figure-plain">{{ amount(q.total) }}</div>
                <p class="small text-body-secondary mt-1 mb-0">{{ monthlyLine }}</p>
              </div>
              <div class="col-md-5 order-2 order-md-1">
                <div v-if="q.status === 'pending'" class="bc-row-line">
                  <span class="text-body-secondary">{{ t("portalQuote.validUntil") }}</span>
                  <span class="text-end">{{
                    t("portalQuote.validOn", { date: calendarDay(q.valid_until), when })
                  }}</span>
                </div>
              </div>
            </template>
            <div class="col-md-3 order-1 order-md-2">
              <div class="d-grid gap-2">
                <a v-if="q.status === 'expired' && ask" :href="ask" class="btn btn-primary">{{
                  t("portalQuote.ask")
                }}</a>
                <a :href="quotePDF(q.number)" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
                  <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalQuote.pdf") }}
                </a>
              </div>
            </div>
          </div>
        </div>
      </div>
      <QuoteSheet
        :quote="q"
        :business="q.sent_as.business"
        :customer="q.sent_as.customer"
        :show-rates="q.sent_as.show_rates"
      />
    </div>
  </template>
</template>
