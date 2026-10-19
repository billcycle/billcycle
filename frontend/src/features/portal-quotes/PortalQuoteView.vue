<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import type { OpenedQuote } from "@/features/links/api";
import { approveQuote, declineQuote, getQuote, quotePDF } from "@/features/portal-quotes/api";
import QuoteApproveForm from "@/features/portal-quotes/components/QuoteApproveForm.vue";
import QuoteDeclineModal from "@/features/portal-quotes/components/QuoteDeclineModal.vue";
import QuoteStarts from "@/features/portal-quotes/components/QuoteStarts.vue";
import { useApproving } from "@/features/portal-quotes/composables/useApproving";
import { useQuoteStarts } from "@/features/portal-quotes/composables/useQuoteStarts";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useBusinessStore } from "@/stores/business";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, dayAndYear, fromToday, localDay, longDay, timeOfDay } from "@/utils/dates";

// One of the customer's quotes in the portal, as the drawing's portal-quote has it in layout B: back to Quotes; the
// number with where it stands, what it is for and when it was sent; a box across the top with what it comes to once
// and then every month, the deposit approving it sends, the last day it can be approved, Approve, Decline and Download
// PDF, with What approving starts under them; and the quote as it was last sent, as its PDF prints.
//
// Approve opens the drawing's window: what it comes to, What approving starts, the terms, the name typed to sign it,
// which starts as the person signed in, and the box ticked; Approve quote approves it, and the box then says by whom,
// when and signed how, with what it came to, Download PDF and See invoices, and What it started. Decline opens the
// window asking why, and declining goes back to Quotes, as drawn. A quote declined (not drawn) says by whom and when,
// with the reason given, Ask for a new quote and Download PDF. Staff viewing the portal as the customer see the
// buttons, which do nothing for them. A quote in another currency than the customer is billed in says so in place of
// Approve. A quote answered, changed or run out since the page was opened is read again, saying why. While Settings ›
// Customer portal has answering quotes turned off, Approve and Decline are left out, and the box says whom to write to.
//
// A quote that ran out says so in the box, in the words its link uses: when it was valid until, that it can no longer
// be approved, and Ask for a new quote, an email to the business's address with the quote's number in its subject.
//
// A number that is not one of the customer's quotes is the not-found page, at the address asked for.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useQuoteWords();
const { starts } = useQuoteStarts();
const session = usePortalSessionStore();
const waiting = usePortalQuotesStore();
const toasts = useToastsStore();
const viewing = computed(() => session.me?.viewing != null);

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
// Under the one-time total: what comes every month after it, or, for a quote with nothing monthly, that it is one
// payment, as the quote's link says it.
const monthlyLine = computed(() =>
  q.value && q.value.monthly_total > 0
    ? t("portalQuote.thenMonthly", { amount: amount(q.value.monthly_total) })
    : t("portalQuote.onePayment"),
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

const business = computed(() => q.value?.sent_as.business.name ?? "");
// facts are the business's as the server says them now, whose Settings › Customer portal may keep answering quotes
// with staff: Approve and Decline are then left out, and the page says whom to write to instead.
const facts = useBusinessStore();
const deposit = computed(() => !!q.value && q.value.deposit > 0);
// A quote in another currency than the customer is billed in now cannot be approved until it is sent again.
const otherCurrency = computed(() => {
  const v = q.value;
  return v && v.billed_in && v.billed_in !== v.currency
    ? t(business.value ? "quoteAnswer.otherCurrency" : "quoteAnswer.otherCurrencyNoName", {
        quote: v.currency,
        billed: v.billed_in,
        business: business.value,
      })
    : "";
});

// notice is why an answer was refused, once the quote has been read again.
const notice = ref("");
const approvingOpen = ref(false);
const declining = ref(false);
const approving = useApproving(
  () => q.value,
  (a) => approveQuote(number.value, a),
  (now) => {
    quote.data.value = now;
    approvingOpen.value = false;
    toasts.success(approvedToast(now.started.map((i) => i.part)));
    void waiting.load();
  },
  async (said) => {
    notice.value = said;
    approvingOpen.value = false;
    await quote.load();
  },
);
// approvedToast says the quote is approved and the business told, and which invoice is on its way when the approval
// sent one: by name, or, from a business with none yet, as staff.
function approvedToast(sent: string[]): string {
  const name = business.value;
  if (sent.includes("deposit")) {
    return name
      ? t("quoteAnswer.approvedToastDeposit", { business: name })
      : t("quoteAnswer.approvedToastDepositNoName");
  }
  if (sent.includes("one_time")) {
    return name
      ? t("quoteAnswer.approvedToastInvoice", { business: name })
      : t("quoteAnswer.approvedToastInvoiceNoName");
  }
  return name ? t("quoteAnswer.approvedToast", { business: name }) : t("quoteAnswer.approvedToastNoName");
}
function approve(): void {
  notice.value = "";
  approving.start();
  approvingOpen.value = true;
}
function decline(): void {
  notice.value = "";
  declining.value = true;
}
const sendDecline = (reason: string): Promise<OpenedQuote> =>
  declineQuote(number.value, { version: q.value?.version ?? 0, reason });
async function declined(now: OpenedQuote): Promise<void> {
  toasts.success(
    business.value
      ? t("quoteAnswer.declinedToast", { number: now.number, business: business.value })
      : t("quoteAnswer.declinedToastNoName", { number: now.number }),
  );
  void waiting.load();
  await router.push({ name: "portal-quotes" });
}

// Who answered, as the box says it: "by Dana Whitlock", over "December 6, 2026 at 10:14 AM, signed “Dana
// Whitlock”"; a yes given to staff says how: "December 5, 2026, by phone".
const answeredBy = computed(() => (q.value?.decision ? t("quoteAnswer.by", { by: q.value.decision.by }) : ""));
const answeredWhen = computed(() => {
  const d = q.value?.decision;
  if (!d) {
    return "";
  }
  if (d.through === "staff") {
    return t("quoteAnswer.givenOn", {
      date: longDay(d.given_on),
      how: d.given_as ? t(`quoteAnswer.given.${d.given_as}`) : "",
    });
  }
  const when = { date: longDay(localDay(d.decided_at)), time: timeOfDay(d.decided_at) };
  return d.typed_name ? t("quoteAnswer.signedAt", { ...when, name: d.typed_name }) : t("quoteAnswer.answeredAt", when);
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
                  {{ business ? t("portalQuote.ranOutWhy", { business }) : t("portalQuote.ranOutWhyNoName") }}
                </p>
              </div>
            </template>
            <template v-else-if="q.status === 'approved' || q.status === 'declined'">
              <div class="col-md-4">
                <div class="bc-label">{{ words.status(q.status) }}</div>
                <div v-if="answeredBy" class="h3 mb-0">{{ answeredBy }}</div>
                <p v-if="answeredWhen" class="small text-body-secondary mt-1 mb-0">{{ answeredWhen }}</p>
              </div>
              <div v-if="q.status === 'approved'" class="col-md-5 order-2 order-md-1">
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
                  <span class="text-body-secondary">{{
                    t("quoteAnswer.deposit", { percent: q.deposit_percent })
                  }}</span>
                  <span class="text-end"
                    ><span class="bc-money">{{ amount(q.deposit) }}</span></span
                  >
                </div>
              </div>
              <div v-else class="col-md-5 order-2 order-md-1">
                <div v-if="q.decision?.reason" class="small" data-test="reason">
                  <div class="bc-label mb-1">{{ t("quoteAnswer.reasonGiven") }}</div>
                  <span>{{ t("quoteAnswer.reason", { reason: q.decision.reason }) }}</span>
                </div>
              </div>
            </template>
            <template v-else>
              <div class="col-md-4">
                <div class="bc-label">{{ t("portalQuote.onceTotal") }}</div>
                <div class="bc-figure-plain">{{ amount(q.total) }}</div>
                <p class="small text-body-secondary mt-1 mb-0">{{ monthlyLine }}</p>
              </div>
              <div class="col-md-5 order-2 order-md-1">
                <div v-if="notice" class="alert alert-warning small" role="alert">{{ notice }}</div>
                <div v-if="deposit" class="bc-row-line">
                  <span class="text-body-secondary">{{
                    t("quoteAnswer.depositOnApproval", { percent: q.deposit_percent })
                  }}</span>
                  <span class="text-end"
                    ><span class="bc-money">{{ amount(q.deposit) }}</span></span
                  >
                </div>
                <div class="bc-row-line">
                  <span class="text-body-secondary">{{ t("portalQuote.validUntil") }}</span>
                  <span class="text-end">{{
                    t("portalQuote.validOn", { date: calendarDay(q.valid_until), when })
                  }}</span>
                </div>
                <p v-if="otherCurrency" class="small text-danger mt-2 mb-0" data-test="other-currency">
                  {{ otherCurrency }}
                </p>
                <PortalTurnedOff v-if="!facts.portal.approve" what="approve" class="mt-2" />
              </div>
            </template>
            <div class="col-md-3 order-1 order-md-2">
              <div class="d-grid gap-2">
                <template v-if="q.status === 'pending' && facts.portal.approve">
                  <button
                    v-if="!otherCurrency"
                    type="button"
                    class="btn btn-primary"
                    :disabled="viewing"
                    @click="approve"
                  >
                    {{ t("quoteAnswer.approve") }}
                  </button>
                  <button type="button" class="btn btn-outline-secondary" :disabled="viewing" @click="decline">
                    {{ t("quoteAnswer.decline") }}
                  </button>
                </template>
                <a
                  v-if="(q.status === 'expired' || q.status === 'declined') && ask"
                  :href="ask"
                  :class="['btn', q.status === 'expired' ? 'btn-primary' : 'btn-outline-secondary']"
                  >{{ t("portalQuote.ask") }}</a
                >
                <a :href="quotePDF(q.number)" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
                  <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalQuote.pdf") }}
                </a>
                <RouterLink
                  v-if="q.status === 'approved' && q.started.length > 0"
                  :to="{ name: 'portal-invoices' }"
                  class="btn btn-outline-secondary"
                  >{{ t("quoteAnswer.seeInvoices") }}</RouterLink
                >
              </div>
            </div>
          </div>
          <template v-if="(q.status === 'pending' || q.status === 'approved') && starts(q).length > 0">
            <hr class="my-3" />
            <div class="bc-label mb-2">
              {{ q.status === "approved" ? t("quoteAnswer.started") : t("quoteAnswer.starts") }}
            </div>
            <QuoteStarts :items="starts(q)" />
          </template>
        </div>
      </div>
      <QuoteSheet
        :quote="q"
        :business="q.sent_as.business"
        :customer="q.sent_as.customer"
        :show-rates="q.sent_as.show_rates"
        :billed="{ ...q.billed_from, first: q.subscription?.made ?? false }"
        :fields="q.sent_as.fields"
        :customer-fields="q.sent_as.customer_fields"
      />
    </div>
    <BaseModal
      v-model:open="approvingOpen"
      :title="t('quoteAnswer.approveTitle', { number: q.number })"
      size="lg"
      @submit="approving.submit()"
    >
      <div v-if="approving.problem.value" class="alert alert-danger" role="alert">{{ approving.problem.value }}</div>
      <QuoteApproveForm
        v-model:name="approving.name.value"
        v-model:agreed="approving.agreed.value"
        :quote="q"
        :refused="approving.refused.value"
        :said="approving.said.value"
      />
      <template #footer>
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
          {{ t("quoteAnswer.cancel") }}
        </button>
        <button type="submit" class="btn btn-primary" :disabled="approving.busy.value">
          {{ t("quoteAnswer.approveQuote") }}
        </button>
      </template>
    </BaseModal>
    <QuoteDeclineModal
      v-model:open="declining"
      :number="q.number"
      :business="business"
      :send="sendDecline"
      @done="declined"
      @stale="quote.load()"
    />
  </template>
</template>
