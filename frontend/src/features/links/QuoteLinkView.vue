<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { ApiError, errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { useAction } from "@/composables/useAction";
import { usePageTitle } from "@/composables/usePageTitle";
import { getQuoteLink, quoteLinkPDF, renewQuoteLink, type OpenedQuote, type Stopped } from "@/features/links/api";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { calendarDay, fromToday, localDay, longDay } from "@/utils/dates";

// What Review quote in a quote's email opens, at /q/{token}, without signing in, as the drawing's: under the bar, the
// quote as it was last sent, and beside it what it comes to once and then every month, the last day it can be
// approved, Download PDF, whom to ask, and that the link opens this quote alone, with the way to sign in to the
// account. On a phone the box comes first. Approving and declining join as they are built.
//
// A quote that ran out says so in its box: when it was valid until, that it can no longer be approved, and Ask for a
// new quote, an email to the business's address with the quote's number in its subject.
//
// A link that has run out (links last 90 days) is the expired page instead, as an invoice's is: which quote it opened
// and when it stopped, and Email me a new link, which sends a fresh one to the address this one was sent to, masked; a
// link staff copied was sent to nobody, so it says to ask for one. Either way a customer can sign in instead. A link
// that opens nothing is the not-found page, at the address asked for.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useQuoteWords();

const token = computed(() => String(route.params.token ?? ""));
const opened = ref<OpenedQuote | null>(null);
const stopped = ref<Stopped | null>(null);
const loadError = ref("");

// stoppedOf is what a link that has run out said of itself, read for the types it should be.
function stoppedOf(e: ApiError): Stopped {
  const text = (v: unknown): string => (typeof v === "string" ? v : "");
  return { number: text(e.details.number), stopped_at: text(e.details.stopped_at), sent_to: text(e.details.sent_to) };
}

watch(
  token,
  async (now) => {
    if (!now) {
      return;
    }
    opened.value = null;
    stopped.value = null;
    loadError.value = "";
    try {
      const o = await getQuoteLink(now);
      if (token.value === now) {
        opened.value = o;
      }
    } catch (e) {
      if (token.value !== now) {
        return;
      }
      if (isRefusal(e, "link_expired")) {
        stopped.value = stoppedOf(e);
      } else if (isRefusal(e, "not_found")) {
        await router.replace({
          name: "not-found",
          params: { pathMatch: route.path.slice(1).split("/") },
          query: route.query,
          hash: route.hash,
        });
      } else {
        loadError.value = errorMessage(e);
      }
    }
  },
  { immediate: true },
);

usePageTitle(() =>
  opened.value ? t("links.quote.title", { number: opened.value.number }) : stopped.value ? t("links.expired") : "",
);

const amount = (minor: number): string => words.amount(minor, opened.value?.currency ?? "USD");
const monthlyLine = computed(() =>
  opened.value && opened.value.monthly_total > 0
    ? t("links.quote.thenMonthly", { amount: amount(opened.value.monthly_total) })
    : t("links.quote.nothingMonthly"),
);
const when = computed(() => (opened.value ? fromToday(opened.value.valid_until, opened.value.today) : ""));
const validOn = computed(() =>
  opened.value ? t("links.quote.validOn", { date: calendarDay(opened.value.valid_until), when: when.value }) : "",
);
const questions = computed(() => {
  const phone = opened.value?.sent_as.business.phone ?? "";
  return phone ? t("links.quote.questionsCall", { phone }) : t("links.quote.questions");
});
// Ask for a new quote: an email to the business, about this quote, by its number.
const ask = computed(() => {
  const o = opened.value;
  if (!o?.sent_as.business.email) {
    return "";
  }
  const subject = encodeURIComponent(t("links.quote.askSubject", { number: o.number }));
  return `mailto:${o.sent_as.business.email}?subject=${subject}`;
});

// Email me a new link sends one, once; the page then says where it went.
const sentTo = ref("");
const renewing = useAction(async () => {
  sentTo.value = (await renewQuoteLink(token.value)).sent_to;
});
</script>

<template>
  <BarePage :bar="opened ? t('links.bar') : ''">
    <div v-if="opened" class="bc-bare-doc">
      <div class="row g-4">
        <div class="col-lg-8 order-2 order-lg-1">
          <QuoteSheet
            :quote="opened"
            :business="opened.sent_as.business"
            :customer="opened.sent_as.customer"
            :show-rates="opened.sent_as.show_rates"
          />
        </div>
        <div class="col-lg-4 order-1 order-lg-2">
          <div class="d-grid gap-3">
            <div class="card">
              <div class="card-body">
                <template v-if="opened.status === 'expired'">
                  <div class="bc-label">{{ t("links.quote.expired") }}</div>
                  <div class="bc-figure">{{ amount(opened.total) }}</div>
                  <p class="small text-danger fw-semibold mt-1">
                    {{ t("links.quote.ranOut", { date: longDay(opened.valid_until), when }) }}
                  </p>
                  <p class="small text-body-secondary">
                    {{ t("links.quote.ranOutWhy", { business: opened.sent_as.business.name }) }}
                  </p>
                  <div class="d-grid gap-2">
                    <a v-if="ask" :href="ask" class="btn btn-primary">{{ t("links.quote.ask") }}</a>
                    <a
                      :href="quoteLinkPDF(token)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.pdf") }}
                    </a>
                  </div>
                </template>
                <template v-else>
                  <div class="bc-label">{{ t("links.quote.onceTotal") }}</div>
                  <div class="bc-figure">{{ amount(opened.total) }}</div>
                  <p class="small text-body-secondary mt-1 mb-3">{{ monthlyLine }}</p>
                  <div class="bc-row-line">
                    <span class="text-body-secondary">{{ t("links.quote.validUntil") }}</span>
                    <span class="text-end">{{ validOn }}</span>
                  </div>
                  <div class="d-grid gap-2 mt-3">
                    <a
                      :href="quoteLinkPDF(token)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.pdf") }}
                    </a>
                  </div>
                  <p class="small text-body-secondary mt-3 mb-0">{{ questions }}</p>
                  <hr />
                  <p class="small text-body-secondary mb-0">
                    <i class="bi bi-shield-check" aria-hidden="true"></i> {{ t("links.quote.safe") }}
                    <I18nT keypath="links.account" scope="global">
                      <template #signIn>
                        <RouterLink :to="{ name: 'portal-signin' }">{{ t("links.accountSignIn") }}</RouterLink>
                      </template>
                    </I18nT>
                  </p>
                </template>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-else-if="stopped" class="card bc-bare-card">
      <div class="card-body">
        <template v-if="sentTo">
          <EntryHead icon="envelope-check" tone="primary" :title="t('links.renewed')" />
          <p class="mb-0">{{ t("links.quote.renewedBody", { number: stopped.number, address: sentTo }) }}</p>
        </template>
        <template v-else>
          <EntryHead icon="link-45deg" tone="warning" :title="t('links.expired')" />
          <I18nT keypath="links.quote.stopped" tag="p" scope="global">
            <template #number
              ><b class="text-nowrap">{{ stopped.number }}</b></template
            >
            <template #date>{{ stopped.stopped_at ? longDay(localDay(stopped.stopped_at)) : "" }}</template>
          </I18nT>
          <p class="mb-4">
            {{ stopped.sent_to ? t("links.quote.still", { address: stopped.sent_to }) : t("links.quote.stillAsk") }}
          </p>
          <div v-if="renewing.error.value" class="alert alert-danger" role="alert">{{ renewing.error.value }}</div>
          <div class="d-grid gap-2">
            <button
              v-if="stopped.sent_to"
              type="button"
              class="btn btn-primary"
              :disabled="renewing.busy.value"
              @click="renewing.run()"
            >
              {{ t("links.renew") }}
            </button>
            <RouterLink :to="{ name: 'portal-signin' }" class="btn btn-outline-secondary">{{
              t("links.quote.signInAll")
            }}</RouterLink>
          </div>
        </template>
      </div>
    </div>

    <div v-else-if="loadError" class="card bc-bare-card">
      <div class="card-body">
        <div class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
      </div>
    </div>
  </BarePage>
</template>
