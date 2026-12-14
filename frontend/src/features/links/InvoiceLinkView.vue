<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { ApiError, errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import BaseFigure from "@/components/BaseFigure.vue";
import EntryHead from "@/components/EntryHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useAction } from "@/composables/useAction";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import { usePortalLengths } from "@/composables/usePortalLengths";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import {
  getLink,
  linkPDF,
  linkReceipt,
  renewLink,
  type Linked,
  type LinkTried,
  type Stopped,
} from "@/features/links/api";
import LinkPaying from "@/features/links/components/LinkPaying.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { receiptNumber } from "@/features/payments/receipt";
import type { PayWay } from "@/features/portal-pay/api";
import { useBusinessStore } from "@/stores/business";
import { daysApart, localDay, longDay, monthDay, weekdayAndDay } from "@/utils/dates";
import { feeTerms } from "@/utils/fees";
import { inRow, sentences } from "@/utils/lists";

// What View invoice in an email opens, at /i/{token}, without signing in, as the drawing's: under the bar, the invoice
// as it was sent, stamped with where it stands, and beside it what is owed and by when, Pay while it can be paid online,
// and the ways it can be, with what each costs; and that the link opens this invoice alone, so it is safe to forward,
// with the way to sign in to the account. Download PDF saves it as its PDF prints, void or not. A void invoice is owed
// nothing, and says so. One payments have paid some of is owed what is left. On a phone the box comes first.
//
// Pay puts the drawing's paying box in place of what is owed (LinkPaying), and a payment made there reads the invoice
// again. Paid in full, it has the drawing's paid box in place of what is owed: stamped Paid, with thanks, what it came
// to and how it was paid and when, by one card or with PayPal, or else the day it was paid in full; where the receipt
// went, once paid on the page; and Download receipt, of what paid it, with Download invoice. PayPal's page sends
// whoever paid there back to the link, which then shows that box, as a card's payment does. Nothing is left to pay,
// so the box no longer says the link is safe to forward to whoever pays; the bar's Sign in still leads to the account.
// A part of it paid on the page thanks whoever paid over what is still owed (not drawn).
//
// A bank payment takes days to clear, and the invoice keeps where it stands and its whole balance until the bank
// answers: the box says how much is clearing and that nothing more is due, or what is still due beside it, which is all
// that Pay offers. Made on the page, the payment is said to be on its way, with the day it should clear by, in the
// words of the portal's page after paying (not drawn).
//
// A link that has run out (links last 90 days) is the drawing's expired page instead: which invoice it opened and when
// it stopped, and Email me a new link, which sends a fresh one to the address this one was sent to, masked; a link staff
// copied was sent to nobody, and one sent to somebody since taken off the customer is not sent again, so both say to ask
// for one. Either way a customer can sign in instead, to see every invoice they have. A link that opens nothing is the
// not-found page, at the address asked for.
//
// An overdue invoice with a late fee standing says, after how late it is, as drawn, the fee and the day it was added;
// with several, what they come to and the day the last was.
//
// While Settings › Customer portal keeps links from paying, so that a link forwarded to the wrong person cannot be paid
// from, Pay is Sign in to pay, which opens the invoice in the portal once signed in, while it could be paid there; and
// while the portal does not take payments either, the box says to write to the business to pay by check or bank
// transfer (neither drawn).
const { t, locale } = useI18n();
const lengths = usePortalLengths();
const route = useRoute();
const router = usePageRouter();
const words = useInvoiceWords();
const payWords = usePaymentWords();
const business = useBusinessStore();

const token = String(route.params.token);
const opened = ref<Linked | null>(null);
const stopped = ref<Stopped | null>(null);
const loadError = ref("");
const toasts = usePageToasts(() => opened.value?.number);

// stoppedOf is what a link that has run out said of itself, read for the types it should be.
function stoppedOf(e: ApiError): Stopped {
  const text = (v: unknown): string => (typeof v === "string" ? v : "");
  return { number: text(e.details.number), stopped_at: text(e.details.stopped_at), sent_to: text(e.details.sent_to) };
}

// paying is whether the paying box is open; returning is the reference of a payment a bank's own approval page, or
// PayPal's, sent whoever pays back to ask after, which opens it, and from the way it was made; left is whether they
// came back from PayPal's without having paid there; paid is what came of the payment made on the page, once one was.
const paying = ref(false);
const returning = ref("");
const from = ref<PayWay>("card");
const left = ref(false);
const paid = ref<LinkTried | null>(null);

async function open(): Promise<void> {
  const back = route.query.paying;
  if (typeof back === "string" && back) {
    // PayPal adds a query of its own to the address the server gave it (its token), and cancelled=1 is the server's
    // own, on the address for giving up.
    returning.value = back;
    from.value = typeof route.query.token === "string" ? "paypal" : "card";
    left.value = route.query.cancelled === "1";
    paying.value = true;
    await router.replace({ query: {} });
  }
  try {
    opened.value = await getLink(token);
  } catch (e) {
    if (isRefusal(e, "link_expired")) {
      stopped.value = stoppedOf(e);
    } else if (isRefusal(e, "not_found")) {
      await router.notFound();
    } else {
      loadError.value = errorMessage(e);
    }
  }
}
void open();

usePageTitle(() =>
  opened.value ? t("links.title", { number: opened.value.number }) : stopped.value ? t("links.expired") : "",
);

const amount = (minor: number): string => words.amount(minor, opened.value?.currency ?? "USD");
const late = computed(() =>
  opened.value?.status === "overdue" ? Math.max(1, daysApart(opened.value.due_on, opened.value.today)) : 0,
);
const label = computed(() => {
  const s = opened.value?.status;
  return s === "void" ? t("links.nothingOwed") : s === "overdue" ? t("links.overdue") : t("links.amountDue");
});
const line = computed(() => {
  const o = opened.value;
  if (!o) {
    return "";
  }
  if (o.status === "void") {
    return t("links.voided");
  }
  const date = longDay(o.due_on);
  if (!late.value) {
    return t("links.due", { date });
  }
  const was = t("links.wasDue", { date, n: late.value }, late.value);
  const fees = o.late_fees;
  if (fees.length === 0) {
    return was;
  }
  const said = {
    amount: amount(fees.reduce((sum, f) => sum + f.total, 0)),
    day: monthDay(fees[fees.length - 1]!.added_on),
  };
  return `${was} ${fees.length === 1 ? t("links.feeAdded", said) : t("links.feesAdded", said)}`;
});

// Once paid on the page, the invoice is read again, for what it owes now and how it was paid.
async function madePayment(tried: LinkTried): Promise<void> {
  if (toasts.gone()) {
    // Whoever paid has gone on, to sign in, say, and is told there, by the number of the receipt.
    const said = tried.status === "processing" ? "paymentDone.onItsWay" : "paymentDone.title";
    toasts.success(t(said), receiptNumber(tried.number));
    return;
  }
  paid.value = tried;
  paying.value = false;
  returning.value = "";
  left.value = false;
  await reread();
}
async function reread(): Promise<void> {
  loadError.value = "";
  try {
    opened.value = await getLink(token);
  } catch (e) {
    loadError.value = errorMessage(e);
  }
}

// The ways the invoice can be paid online, under Pay, each saying what it costs while a card or PayPal costs more;
// said only while it tells more than Pay does: a fee, or a choice of ways.
const ways = computed(() => {
  const p = opened.value?.pay;
  if (!p) {
    return "";
  }
  const terms = (f: { percent: number; fixed: number }) =>
    f.percent > 0 || f.fixed > 0 ? feeTerms(f.percent, f.fixed, p.currency, locale.value) : "";
  const fee = p.methods.includes("card") ? terms(p.card_fee) : "";
  const palFee = p.methods.includes("paypal") ? terms(p.paypal_fee) : "";
  if (!fee && !palFee && p.methods.length < 2) {
    return "";
  }
  const list = p.methods.map((m) => {
    switch (m) {
      case "card":
        return fee ? t("links.wayCard", { fee }) : t("links.wayCardPlain");
      case "paypal":
        return palFee ? t("links.wayPayPal", { fee: palFee }) : t("links.wayPayPalPlain");
      default:
        return fee || palFee ? t("links.wayBank") : t("links.wayBankPlain");
    }
  });
  const all =
    list.length < 2
      ? list.join("")
      : t("invoices.sheet.or", { first: inRow(list.slice(0, -1)), last: list[list.length - 1] });
  return t("links.ways", { ways: all });
});
// The payment the paid box names: the one made on the page, or the one that paid it.
const paidBy = computed(() => {
  const o = opened.value;
  if (!o) {
    return null;
  }
  return o.payments.find((p) => p.number === paid.value?.number) ?? (o.payments.length === 1 ? o.payments[0]! : null);
});
// How it was paid in full: by one card, or with PayPal, with how much and when; or else the day it was paid in full.
const paidLine = computed(() => {
  const o = opened.value!;
  const p = paidBy.value;
  if (o.payments.length === 1 && p && p.method === "card") {
    return t("links.paidByCard", {
      amount: amount(p.amount),
      card: payWords.how({ ...p, reference: "" }),
      date: longDay(p.received_on),
    });
  }
  if (o.payments.length === 1 && p && p.method === "paypal") {
    return t("links.paidByPayPal", { amount: amount(p.amount), date: longDay(p.received_on) });
  }
  return t("links.paidLine", { amount: amount(o.total), date: o.paid_on ? longDay(o.paid_on) : "" });
});
const receiptTo = computed(() =>
  paid.value && paid.value.receipt_to.length > 0
    ? t("links.receiptTo", { to: payWords.toWhom(paid.value.receipt_to) })
    : "",
);
// A bank payment made on the page, which is clearing: on its way, and the day it should clear by.
const bankStarted = computed(() =>
  paid.value?.clears_on && opened.value?.status !== "paid"
    ? t("links.bankStarted.rest", { day: weekdayAndDay(paid.value.clears_on) })
    : "",
);
// What a bank payment is clearing of it, and what is still due beside it.
const clearing = computed(() => {
  const o = opened.value;
  if (!o || o.clearing <= 0 || o.status === "paid") {
    return "";
  }
  const rest = Math.max(o.balance - o.clearing, 0);
  return rest > 0
    ? t("portal.clearingPart", { amount: amount(o.clearing), rest: amount(rest) })
    : t("portal.clearingAll", { amount: amount(o.clearing) });
});
// A part paid on the page, which still owes the rest.
const partPaid = computed(() => {
  const p = opened.value?.payments.find((x) => x.number === paid.value?.number);
  if (!p || opened.value?.status === "paid") {
    return "";
  }
  return sentences([
    t("links.partPaid", { amount: amount(p.amount), card: payWords.how({ ...p, reference: "" }) }),
    receiptTo.value,
  ]);
});

// Sign in to pay opens the invoice in the portal once whoever holds the link has signed in. While the portal does not
// take payments either, an invoice still owed says how else it can be paid.
const signInToPay = computed(() => ({
  name: "portal-signin",
  query: { next: router.resolve({ name: "portal-invoice", params: { number: opened.value?.number ?? "" } }).path },
}));
const payOff = computed(() => {
  const o = opened.value;
  const p = business.portal;
  return !!o && o.status !== "void" && o.balance > o.clearing && !p.pay_from_link && !p.pay;
});

// Email me a new link sends one, once; the page then says where it went.
const sentTo = ref("");
const renewing = useAction(async () => {
  sentTo.value = (await renewLink(token)).sent_to;
});
</script>

<template>
  <BarePage :bar="opened ? t('links.bar') : ''">
    <div v-if="opened" class="bc-bare-doc">
      <div class="row g-4">
        <div class="col-lg-8 order-2 order-lg-1">
          <InvoiceSheet
            :invoice="opened"
            :business="opened.sent_as.business"
            :customer="opened.sent_as.customer"
            :language="opened.sent_as.language"
            :show-rates="opened.sent_as.show_rates"
            :tax-heading="opened.sent_as.tax_heading"
            :foot-note="opened.sent_as.foot_note"
            :paying="opened.sent_as.paying"
            :fields="opened.sent_as.fields"
            :customer-fields="opened.sent_as.customer_fields"
          />
        </div>
        <div class="col-lg-4 order-1 order-lg-2">
          <div class="d-grid gap-3">
            <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
            <LinkPaying
              v-if="paying && opened.pay"
              :token="token"
              :number="opened.number"
              :pay="opened.pay"
              :returning="returning"
              :from="from"
              :left="left"
              @paid="madePayment"
              @changed="reread"
            />
            <div v-else class="card">
              <div class="card-body">
                <div v-if="opened.status === 'paid'" class="text-center py-2">
                  <span class="bc-stamp" data-status="paid" style="font-size: 1.5rem">{{ t("links.paidStamp") }}</span>
                  <h2 class="h5 mt-3">{{ t("links.paidThanks") }}</h2>
                  <p class="text-body-secondary small">{{ sentences([paidLine, receiptTo]) }}</p>
                  <div class="d-grid gap-2">
                    <a
                      v-if="paidBy"
                      :href="linkReceipt(token, paidBy.number)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                    >
                      <i class="bi bi-download" aria-hidden="true"></i>{{ t("links.paidReceipt") }}
                    </a>
                    <a :href="linkPDF(token)" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.paidPdf") }}
                    </a>
                  </div>
                </div>
                <template v-else>
                  <div v-if="partPaid" class="alert alert-success small d-flex gap-2 align-items-start" role="status">
                    <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
                    <div class="flex-grow-1 min-w-0">{{ partPaid }}</div>
                  </div>
                  <div v-if="bankStarted" class="alert alert-info small d-flex gap-2 align-items-start" role="status">
                    <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
                    <div class="flex-grow-1 min-w-0">
                      <b>{{ t("links.bankStarted.title") }}</b> {{ bankStarted }}
                    </div>
                  </div>
                  <div class="bc-label">{{ label }}</div>
                  <BaseFigure :said="amount(opened.balance)" />
                  <p class="small mt-1" :class="late ? 'text-danger fw-semibold' : 'text-body-secondary'">{{ line }}</p>
                  <p v-if="clearing" class="small text-body-secondary d-flex gap-2">
                    <i class="bi bi-hourglass-split text-primary flex-none" aria-hidden="true"></i>
                    <span>{{ clearing }}</span>
                  </p>
                  <div class="d-grid gap-2">
                    <button v-if="opened.pay" type="button" class="btn btn-primary" @click="paying = true">
                      {{ t("links.pay", { amount: amount(opened.pay.owed) }) }}
                    </button>
                    <RouterLink v-else-if="opened.sign_in_to_pay" :to="signInToPay" class="btn btn-primary">{{
                      t("links.signInToPay")
                    }}</RouterLink>
                    <a :href="linkPDF(token)" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.pdf") }}
                    </a>
                  </div>
                  <p v-if="ways" class="small text-body-secondary mt-3 mb-0">{{ ways }}</p>
                  <PortalTurnedOff v-if="payOff" what="pay_from_link" class="mt-3" />
                  <hr />
                  <p class="small text-body-secondary mb-0">
                    <i class="bi bi-shield-check" aria-hidden="true"></i> {{ t("links.safe") }}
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
            {{ t("links.renewedBody", { number: stopped.number, address: sentTo, length: lengths.linksFor.value }) }}
          </p>
        </template>
        <template v-else>
          <EntryHead icon="link-45deg" tone="warning" :title="t('links.expired')" />
          <I18nT keypath="links.stopped" tag="p" scope="global">
            <template #number
              ><b class="text-nowrap">{{ stopped.number }}</b></template
            >
            <template #date>{{ stopped.stopped_at ? longDay(localDay(stopped.stopped_at)) : "" }}</template>
            <template #length>{{ lengths.linksFor.value }}</template>
          </I18nT>
          <p class="mb-4">
            {{ stopped.sent_to ? t("links.still", { address: stopped.sent_to }) : t("links.stillAsk") }}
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
              t("links.signInAll")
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
