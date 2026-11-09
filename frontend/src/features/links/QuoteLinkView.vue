<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { ApiError, errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useAction } from "@/composables/useAction";
import { usePageTitle } from "@/composables/usePageTitle";
import {
  approveQuoteLink,
  declineQuoteLink,
  getQuoteLink,
  quoteLinkPDF,
  renewQuoteLink,
  type OpenedQuote,
  type Stopped,
} from "@/features/links/api";
import { usePortalLengths } from "@/composables/usePortalLengths";
import QuoteApproveForm from "@/features/portal-quotes/components/QuoteApproveForm.vue";
import QuoteDeclineModal from "@/features/portal-quotes/components/QuoteDeclineModal.vue";
import QuoteStarts from "@/features/portal-quotes/components/QuoteStarts.vue";
import { useApproving } from "@/features/portal-quotes/composables/useApproving";
import { useQuoteStarts } from "@/features/portal-quotes/composables/useQuoteStarts";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useBusinessStore } from "@/stores/business";
import { calendarDay, fromToday, localDay, longDay, timeOfDay } from "@/utils/dates";

// What Review quote in a quote's email opens, at /q/{token}, without signing in, as the drawing's: under the bar, the
// quote as it was last sent, and beside it what it comes to once and then every month, the deposit approving it sends,
// the last day it can be approved, Approve, Decline and Download PDF, whom to ask, and that the link opens this quote
// alone, with the way to sign in to the account. On a phone the box comes first.
//
// Approve turns the box into the drawing's Approving: what it comes to, What approving starts, the terms, the name
// typed to sign it and the box ticked, and Approve quote, which approves it for whoever holds the link. The box then
// says it is approved, by whom and when, What it started, and Download the approved quote. Decline opens the portal's
// window, asking why; the box then says it was declined, by whom and when, the reason given, and Ask for a new quote.
// A quote in another currency than the customer is billed in now says so in place of Approve. A quote answered,
// changed or run out since the page was opened is read again, and the box says why the answer was refused.
//
// A quote that ran out says so in its box: when it was valid until, that it can no longer be approved, and Ask for a
// new quote, an email to the business's address with the quote's number in its subject.
//
// A link that has run out (links last 90 days) is the expired page instead, as an invoice's is: which quote it opened
// and when it stopped, and Email me a new link, which sends a fresh one to the address this one was sent to, masked; a
// link staff copied, or one sent to somebody since taken off the customer, says to ask for one. Either way a customer
// can sign in instead. A link that opens nothing is the not-found page, at the address asked for.
//
// While Settings › Customer portal keeps links from answering, as the drawing's note says it can, Approve and Decline
// are Sign in to approve, which opens the quote in the portal once signed in, while the portal takes answers; and while
// it does not either, the box says to write to the business, which records the answer. A link that only opens the quote
// to read, emailed to somebody who does not approve quotes for the customer, shows the same.
const { t } = useI18n();
const lengths = usePortalLengths();
const route = useRoute();
const router = useRouter();
const words = useQuoteWords();
const { starts } = useQuoteStarts();
const portal = computed(() => useBusinessStore().portal);
// Whether the quote can be approved and declined here, by its link.
const answers = computed(() => portal.value.approve_from_link && opened.value?.answers === true);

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
    : t("links.quote.onePayment"),
);
const when = computed(() => (opened.value ? fromToday(opened.value.valid_until, opened.value.today) : ""));
const validOn = computed(() =>
  opened.value ? t("links.quote.validOn", { date: calendarDay(opened.value.valid_until), when: when.value }) : "",
);
const questions = computed(() => {
  const phone = opened.value?.sent_as.business.phone ?? "";
  return phone ? t("links.quote.questionsCall", { phone }) : t("links.quote.questions");
});
// Sign in to approve opens the quote in the portal once whoever holds the link has signed in.
const signInToApprove = computed(() => ({
  name: "portal-signin",
  query: { next: router.resolve({ name: "portal-quote", params: { number: opened.value?.number ?? "" } }).path },
}));

// Ask for a new quote: an email to the business, about this quote, by its number.
const ask = computed(() => {
  const o = opened.value;
  if (!o?.sent_as.business.email) {
    return "";
  }
  const subject = encodeURIComponent(t("links.quote.askSubject", { number: o.number }));
  return `mailto:${o.sent_as.business.email}?subject=${subject}`;
});

const business = computed(() => opened.value?.sent_as.business.name ?? "");
const deposit = computed(() => !!opened.value && opened.value.deposit > 0);
// A quote in another currency than the customer is billed in now cannot be approved until it is sent again.
const otherCurrency = computed(() => {
  const o = opened.value;
  return o && o.billed_in && o.billed_in !== o.currency
    ? t(business.value ? "quoteAnswer.otherCurrency" : "quoteAnswer.otherCurrencyNoName", {
        quote: o.currency,
        billed: o.billed_in,
        business: business.value,
      })
    : "";
});

// mode is the box's: "" for the quote, "approving" for the drawing's Approving. notice is why an answer was refused
// once the quote has been read again.
const mode = ref<"" | "approving">("");
const notice = ref("");
const declining = ref(false);
async function reload(): Promise<void> {
  loadError.value = "";
  try {
    opened.value = await getQuoteLink(token.value);
  } catch (e) {
    // The quote stays as it was read before, and the page says so: the refusal alone would pass it off as the quote
    // that changed.
    loadError.value = errorMessage(e);
  }
}
const approving = useApproving(
  () => opened.value,
  (a) => approveQuoteLink(token.value, a),
  (q) => {
    opened.value = q;
    mode.value = "";
  },
  async (said) => {
    notice.value = said;
    mode.value = "";
    await reload();
  },
);
function approve(): void {
  notice.value = "";
  approving.start();
  mode.value = "approving";
}
function decline(): void {
  notice.value = "";
  declining.value = true;
}
const sendDecline = (reason: string): Promise<OpenedQuote> =>
  declineQuoteLink(token.value, { version: opened.value?.version ?? 0, reason });

// Who answered and when, as the box says it: "Dana Whitlock approved it on December 6, 2026 at 10:14 AM. Fjord Works
// has been told."; a yes given to staff, how it was given: "… approved it on December 6, 2026, by phone."
const answered = computed(() => {
  const d = opened.value?.decision;
  if (!d) {
    return "";
  }
  if (d.answer === "declined") {
    const said = { by: d.by, date: longDay(localDay(d.decided_at)) };
    return business.value
      ? t("quoteAnswer.declinedBy", { ...said, business: business.value })
      : t("quoteAnswer.declinedByNoName", said);
  }
  if (d.through === "staff") {
    return t("quoteAnswer.approvedGiven", {
      by: d.by,
      date: longDay(d.given_on),
      how: d.given_as ? t(`quoteAnswer.given.${d.given_as}`) : "",
    });
  }
  const said = { by: d.by, date: longDay(localDay(d.decided_at)), time: timeOfDay(d.decided_at) };
  return business.value
    ? t("quoteAnswer.approvedBy", { ...said, business: business.value })
    : t("quoteAnswer.approvedByNoName", said);
});
const changedMind = computed(() => {
  const phone = opened.value?.sent_as.business.phone ?? "";
  return phone ? t("quoteAnswer.changedMindCall", { phone }) : t("quoteAnswer.changedMind");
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
            :billed="{ ...opened.billed_from, first: opened.subscription?.made ?? false }"
            :fields="opened.sent_as.fields"
            :customer-fields="opened.sent_as.customer_fields"
          />
        </div>
        <div class="col-lg-4 order-1 order-lg-2">
          <div class="d-grid gap-3">
            <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
            <div class="card">
              <div class="card-body">
                <template v-if="opened.status === 'expired'">
                  <div class="bc-label">{{ t("links.quote.expired") }}</div>
                  <div class="bc-figure">{{ amount(opened.total) }}</div>
                  <p class="small text-danger fw-semibold mt-1">
                    {{ t("links.quote.ranOut", { date: longDay(opened.valid_until), when }) }}
                  </p>
                  <p class="small text-body-secondary">
                    {{ business ? t("links.quote.ranOutWhy", { business }) : t("links.quote.ranOutWhyNoName") }}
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
                <template v-else-if="opened.status === 'approved'">
                  <div class="text-center py-2">
                    <span class="bc-stamp" :data-status="words.stamp(opened.status)" style="font-size: 1.5rem">{{
                      words.status(opened.status)
                    }}</span>
                    <h2 class="h5 mt-3">{{ t("quoteAnswer.approvedThanks") }}</h2>
                    <p v-if="answered" class="small text-body-secondary mb-0">{{ answered }}</p>
                  </div>
                  <template v-if="starts(opened).length > 0">
                    <hr />
                    <div class="bc-label mb-2">{{ t("quoteAnswer.started") }}</div>
                    <QuoteStarts :items="starts(opened)" />
                  </template>
                  <div class="d-grid gap-2 mt-3">
                    <a
                      :href="quoteLinkPDF(token)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("quoteAnswer.downloadApproved") }}
                    </a>
                  </div>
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
                <template v-else-if="opened.status === 'declined'">
                  <div class="text-center py-2">
                    <span class="bc-stamp" :data-status="words.stamp(opened.status)" style="font-size: 1.5rem">{{
                      words.status(opened.status)
                    }}</span>
                    <h2 class="h5 mt-3">{{ t("quoteAnswer.declinedTitle") }}</h2>
                    <p v-if="answered" class="small text-body-secondary mb-0">{{ answered }}</p>
                  </div>
                  <hr />
                  <template v-if="opened.decision?.reason">
                    <div class="small" data-test="reason">
                      <div class="bc-label mb-1">{{ t("quoteAnswer.reasonGiven") }}</div>
                      <span>{{ t("quoteAnswer.reason", { reason: opened.decision.reason }) }}</span>
                    </div>
                    <hr />
                  </template>
                  <p class="small text-body-secondary">{{ changedMind }}</p>
                  <div class="d-grid gap-2">
                    <a v-if="ask" :href="ask" class="btn btn-outline-secondary">{{ t("links.quote.ask") }}</a>
                    <a
                      :href="quoteLinkPDF(token)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.pdf") }}
                    </a>
                  </div>
                </template>
                <form
                  v-else-if="mode === 'approving'"
                  novalidate
                  data-test="approving"
                  @submit.prevent="approving.submit()"
                >
                  <div class="bc-label mb-2">{{ t("quoteAnswer.approving", { number: opened.number }) }}</div>
                  <div v-if="approving.problem.value" class="alert alert-danger small" role="alert">
                    {{ approving.problem.value }}
                  </div>
                  <QuoteApproveForm
                    v-model:name="approving.name.value"
                    v-model:agreed="approving.agreed.value"
                    :quote="opened"
                    :refused="approving.refused.value"
                    :said="approving.said.value"
                  />
                  <div class="d-grid gap-2 mt-3">
                    <button type="submit" class="btn btn-primary" :disabled="approving.busy.value">
                      {{ t("quoteAnswer.approveQuote") }}
                    </button>
                    <button type="button" class="btn btn-link" @click="mode = ''">{{ t("quoteAnswer.cancel") }}</button>
                  </div>
                </form>
                <template v-else>
                  <div v-if="notice" class="alert alert-warning small" role="alert">{{ notice }}</div>
                  <div class="bc-label">{{ t("links.quote.onceTotal") }}</div>
                  <div class="bc-figure">{{ amount(opened.total) }}</div>
                  <p class="small text-body-secondary mt-1 mb-3">{{ monthlyLine }}</p>
                  <div v-if="deposit" class="bc-row-line">
                    <span class="text-body-secondary">{{
                      t("quoteAnswer.depositOnApproval", { percent: opened.deposit_percent })
                    }}</span>
                    <span class="text-end"
                      ><span class="bc-money">{{ amount(opened.deposit) }}</span></span
                    >
                  </div>
                  <div class="bc-row-line">
                    <span class="text-body-secondary">{{ t("links.quote.validUntil") }}</span>
                    <span class="text-end">{{ validOn }}</span>
                  </div>
                  <p v-if="otherCurrency" class="small text-danger mt-3 mb-0" data-test="other-currency">
                    {{ otherCurrency }}
                  </p>
                  <div class="d-grid gap-2 mt-3">
                    <template v-if="answers">
                      <button v-if="!otherCurrency" type="button" class="btn btn-primary" @click="approve">
                        {{ t("quoteAnswer.approve") }}
                      </button>
                      <button type="button" class="btn btn-outline-secondary" @click="decline">
                        {{ t("quoteAnswer.decline") }}
                      </button>
                    </template>
                    <RouterLink
                      v-else-if="portal.approve && !otherCurrency"
                      :to="signInToApprove"
                      class="btn btn-primary"
                      >{{ t("links.quote.signInToApprove") }}</RouterLink
                    >
                    <a
                      :href="quoteLinkPDF(token)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.pdf") }}
                    </a>
                  </div>
                  <PortalTurnedOff v-if="!answers && !portal.approve" what="approve_from_link" class="mt-3" />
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
          <p class="mb-0">
            {{
              t("links.quote.renewedBody", { number: stopped.number, address: sentTo, length: lengths.linksFor.value })
            }}
          </p>
        </template>
        <template v-else>
          <EntryHead icon="link-45deg" tone="warning" :title="t('links.expired')" />
          <I18nT keypath="links.quote.stopped" tag="p" scope="global">
            <template #number
              ><b class="text-nowrap">{{ stopped.number }}</b></template
            >
            <template #date>{{ stopped.stopped_at ? longDay(localDay(stopped.stopped_at)) : "" }}</template>
            <template #length>{{ lengths.linksFor.value }}</template>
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

    <QuoteDeclineModal
      v-if="opened"
      v-model:open="declining"
      :number="opened.number"
      :business="business"
      :send="sendDecline"
      @done="(q) => (opened = q)"
      @stale="reload"
    />
  </BarePage>
</template>
