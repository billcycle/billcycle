<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb, usePageTrail } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { useEventWords } from "@/features/payment-events/composables/useEventWords";
import { getDeclinedTry, type ProviderEvent } from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import { useAutopayActions } from "@/features/payments/composables/useAutopayActions";
import { usePaymentWords, type Way } from "@/features/payments/composables/usePaymentWords";
import { APPROVE, useTriesWords } from "@/features/payments/composables/useTriesWords";
import { expiry } from "@/features/portal-pay/saved";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, dayAndTime, dayYearAndTime, localDay, longDay } from "@/utils/dates";
import { feeName } from "@/utils/fees";
import { startSentence } from "@/utils/words";

// One of autopay's tries the bank declined, at /payments/tries/{invoice}/{attempt}, as the drawing's failed try:
// "Autopay try 2 «Failed»", whose it is, the day it was made and the invoice it was at, under Payments › Try 2, which
// leads back to the Failed tab. Over the page, in red, that no money moved, what the bank said and its code (PayPal for
// a PayPal account, as the email that told the customer says it declined), in BillCycle's words for a payment the bank
// wanted the customer to approve, and, for the latest try at an invoice still due, what comes next: the next try and
// its place among them ("the third of 4"), that none is left, or what became of the invoice after the last, as
// Settings › Autopay & retries had it, or after one the bank wanted approved; an invoice paid or voided since says so
// instead.
// On the left what it tried to charge, to which card, with the card fee on top, and that it moved nothing; and the
// invoice it was for, whose row opens it. On the right its details, with the card's expiry while the card is still
// saved, how it was made (by autopay itself, or tried now by staff), and the bank's code by the payment provider's
// name; then its trail, the latest first: the next try, while this is the latest, the email that told the customer it
// failed, with the day it said autopay would try again, and what the provider said of it, each event leading to Payment
// events for a role that may read them.
//
// Try now makes the invoice's next try at once, for a role that may charge, while autopay is retrying it; Ask for a new
// card emails the customer for another, for a role that may turn autopay on, while the invoice is due and autopay was
// declined at it. Both act on the invoice, as its Autopay card's do, and the page is read again after either. A try that
// is not there is the not-found page, at the address asked for.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const payWords = usePaymentWords();
const eventWords = useEventWords();
const triesWords = useTriesWords();

const invoice = computed(() => String(route.params.invoice ?? ""));
const attempt = computed(() => Number(route.params.attempt ?? 0));
const read = useLoad(async () => {
  try {
    return await getDeclinedTry(invoice.value, attempt.value);
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    await router.replace({
      name: "admin-not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });
    return null;
  }
});
const tr = computed(() => read.data.value);
// The try is read again when the address names another, and not at all once it names none, as it does for the moment
// the not-found page takes this one's place.
watch(
  [invoice, attempt],
  ([now]) => {
    if (now) {
      void read.load();
    }
  },
  { immediate: true },
);

const title = computed(() => t("payments.tryView.title", { n: attempt.value }));
usePageTitle(() => (tr.value ? title.value : ""));
usePageCrumb(() => t("payments.tryView.crumb", { n: attempt.value }));
usePageTrail(() => [{ words: t("payments.title"), to: { name: "admin-payments", query: { show: "failed" } } }]);

const amount = (minor: number): string => payWords.amount(minor, tr.value?.currency ?? "USD");
// What went to the invoice, as the try was for it: what it tried to charge, less the card fee on top.
const toward = computed(() => (tr.value ? tr.value.amount - tr.value.fee : 0));
const way = computed<Way>(() => ({
  method: tr.value?.method ?? "card",
  reference: "",
  card: tr.value?.card ?? "",
  bank: tr.value?.bank ?? "",
  last4: tr.value?.last4 ?? "",
}));
const bank = computed(() => tr.value?.method === "bank_account");
// The fee on top, named for the way it was tried and by its terms as they were then: a card's, or PayPal's; by its name
// alone when it kept none (feeName).
const feeLine = computed(() =>
  tr.value
    ? feeName(
        tr.value.method === "paypal" ? "payments.view.payPalFee" : "payments.view.cardFee",
        tr.value.fee_percent,
        tr.value.fee_fixed,
        tr.value.currency,
        locale.value,
      )
    : "",
);
const expires = computed(() => (tr.value?.charged ? expiry(tr.value.charged) : ""));
// The row of What it was for opens the invoice, as drawn; a click on its link is the link's own.
function openInvoice(event: MouseEvent): void {
  if (tr.value && !(event.target as Element).closest("a, button, input")) {
    void router.push({ name: "admin-invoice", params: { number: tr.value.invoice } });
  }
}
const how = computed(() =>
  tr.value?.by ? t("payments.view.autopayNow", { who: tr.value.by }) : t("payments.tryView.own"),
);
const providerName = computed(() => eventWords.provider(tr.value?.provider ?? ""));

// What the bank said, its sentence's stop left off for the code after it; PayPal's words for a PayPal account's try, as
// the email that told the customer says PayPal declined it. A payment the bank, or PayPal, wanted the customer to
// approve is said in BillCycle's words, with the code.
const approve = computed(() => tr.value?.code === APPROVE);
const reason = computed(() => (tr.value?.reason ?? "").trim().replace(/[.!]+$/, ""));
const said = computed(() => {
  const payPal = tr.value?.method === "paypal";
  if (tr.value && approve.value) {
    return t("payments.tryView.saidOwn", {
      reason: triesWords.reason(tr.value).replace(/[.!]+$/, ""),
      code: tr.value.code,
    });
  }
  if (!tr.value || !reason.value) {
    return payPal ? t("payments.tryView.noWhyPayPal") : t("payments.view.returnedNoWhy");
  }
  if (payPal) {
    return tr.value.code
      ? t("payments.tryView.saidPayPal", { reason: reason.value, code: tr.value.code })
      : t("payments.tryView.saidPayPalNoCode", { reason: reason.value });
  }
  return tr.value.code
    ? t("payments.tryView.said", { reason: reason.value, code: tr.value.code })
    : t("payments.tryView.saidNoCode", { reason: reason.value });
});
// What comes next, for the latest try at an invoice still due: the next try, that none is left, or what the last left.
const comes = computed(() => {
  const d = tr.value;
  if (!d) {
    return "";
  }
  if (d.invoice_status === "paid") {
    return t("payments.tryView.paidSince", { invoice: d.invoice });
  }
  if (d.invoice_status === "void") {
    return t("payments.tryView.voidSince", { invoice: d.invoice });
  }
  if (!d.latest) {
    return "";
  }
  switch (d.state) {
    case "retrying":
      return d.next
        ? t("payments.tryView.nextTry", {
            next: longDay(d.next),
            nth: triesWords.nth(d.attempt + 1),
            of: d.of,
          })
        : t("autopayTries.noneLeft");
    case "kept_due":
    case "uncollectible":
      return d.state === "kept_due" && approve.value
        ? triesWords.approveLeft(d.contact || d.customer.name, false)
        : triesWords.gaveUp(d.state, d.paused, d.customer.name, d);
    case "stopped":
      return t("autopayTries.stoppedNote");
    default:
      return "";
  }
});

// What follows the notice's bold words: what the bank said, then what comes next, when anything does.
const notice = computed(() => [said.value, comes.value].filter(Boolean).join(" "));

const due = computed(() => tr.value?.invoice_status === "due");
const canTry = computed(() => due.value && tr.value?.state === "retrying" && session.can("payments.charge"));
const canAsk = computed(
  () =>
    due.value &&
    ["retrying", "kept_due", "uncollectible"].includes(tr.value?.state ?? "") &&
    session.can("autopay.turn_on"),
);
const { trying, asking } = useAutopayActions(
  () => tr.value?.invoice ?? invoice.value,
  () => read.load(),
);
const busy = computed(() => trying.busy.value || asking.busy.value);
const actionError = computed(() => trying.error.value || asking.error.value);

// The trail, the latest first: each email that told the customer the try failed, once it has gone, with the day it
// said autopay would try again, that the try was the last, or that they were to approve the payment; and each event
// the provider sent of it, in red one that says it was declined or that BillCycle could not apply. The next try, while
// this is the latest, heads it.
const DECLINING = ["payment_intent.payment_failed"];
function eventLine(e: ProviderEvent): { keypath: string; tone: string } {
  if (e.status === "failed" && !e.handled) {
    return { keypath: "payments.view.eventFailed", tone: "danger" };
  }
  return { keypath: "payments.view.eventSaid", tone: DECLINING.includes(e.type) ? "danger" : "" };
}
type TrailItem = { at: string; event: ProviderEvent } | { at: string; who: string };
const items = computed<TrailItem[]>(() => {
  const list: TrailItem[] = (tr.value?.events ?? []).map((e) => ({ at: e.received_at, event: e }));
  for (const e of tr.value?.emails ?? []) {
    if (e.status === "sent" && e.sent_at) {
      list.push({ at: e.sent_at, who: e.name || e.to });
    }
  }
  return list.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
});
const emailed = (who: string): string =>
  tr.value?.said
    ? t("payments.tryView.emailed", { who, day: calendarDay(tr.value.said) })
    : approve.value
      ? t("payments.tryView.emailedApprove", { who })
      : t("payments.tryView.emailedLast", { who });
</script>

<template>
  <div v-if="read.error.value" class="alert alert-danger" role="alert">{{ read.error.value }}</div>
  <template v-if="tr">
    <PageHead :title="title">
      <template #title>
        <span>{{ title }}</span>
        <StatusBadge v-bind="payWords.badge('failed')">{{ payWords.status("failed") }}</StatusBadge>
      </template>
      <template #sub>
        <I18nT keypath="payments.view.sub" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: tr.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ tr.customer.name }}</RouterLink
            >
          </template>
          <template #date>{{ longDay(localDay(tr.at)) }}</template>
          <template #how>{{ tr.invoice }}</template>
        </I18nT>
      </template>
      <template v-if="canTry || canAsk" #actions>
        <button
          v-if="canTry"
          type="button"
          class="btn btn-primary d-inline-flex align-items-center gap-2"
          data-test="try-now"
          :disabled="busy"
          @click="trying.run()"
        >
          <i class="bi bi-arrow-repeat" aria-hidden="true"></i>{{ t("autopayTries.tryNow") }}
        </button>
        <button
          v-if="canAsk"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          data-test="ask-for-card"
          :disabled="busy"
          @click="asking.run(tr.contact || tr.customer.name, tr)"
        >
          <i class="bi bi-envelope" aria-hidden="true"></i>{{ triesWords.askFor(tr) }}
        </button>
      </template>
    </PageHead>

    <div v-if="actionError" class="alert alert-danger" role="alert">{{ actionError }}</div>
    <div class="alert alert-danger d-flex gap-2 align-items-start" role="note" data-test="try-notice">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("payments.tryView.noMoney") }}</b> {{ notice }}
      </div>
    </div>

    <div class="row g-4">
      <div class="col-xl-7 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.tryView.tryCard") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="bc-label">{{ t("payments.view.triedOn", { bank: payWords.how(way) }) }}</div>
            <div class="bc-figure">{{ amount(tr.amount) }}</div>
            <div class="mt-3">
              <div class="bc-row-line">
                <span class="text-body-secondary">{{ t("payments.view.towardInvoices") }}</span><span
                  class="text-end bc-money"
                  >{{ amount(toward) }}</span
                >
              </div>
              <div v-if="tr.fee > 0" class="bc-row-line">
                <span class="text-body-secondary">{{ feeLine }}</span><span class="text-end bc-money">{{
                  amount(tr.fee)
                }}</span>
              </div>
              <div v-else class="bc-row-line">
                <span class="text-body-secondary">{{
                  bank ? t("payments.view.processingFee") : t("payments.view.fees")
                }}</span><span class="text-end text-body-secondary">{{
                  bank ? t("payments.view.noFeeBank") : t("payments.view.noFees")
                }}</span>
              </div>
              <div class="bc-row-line">
                <b class="text-body">{{ t("payments.view.moved") }}</b><b class="text-end bc-money">{{ amount(0) }}</b>
              </div>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.whatItWasFor") }}</h2>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("payments.view.invoice") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("payments.view.for") }}</th>
                  <th scope="col" class="bc-money">{{ t("payments.view.tried") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr class="bc-row-open" @click="openInvoice">
                  <td>
                    <RouterLink
                      :to="{ name: 'admin-invoice', params: { number: tr.invoice } }"
                      class="fw-semibold text-reset text-decoration-none text-nowrap"
                      >{{ tr.invoice }}</RouterLink
                    >
                  </td>
                  <td class="d-none d-md-table-cell">{{ tr.title }}</td>
                  <td class="bc-money">{{ amount(toward) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
      <div class="col-xl-5 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.details") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <dl class="bc-dl">
              <dt>{{ t("payments.view.customer") }}</dt>
              <dd>
                <RouterLink
                  :to="{ name: 'admin-customer', params: { slug: tr.customer.slug } }"
                  class="fw-semibold link-body-emphasis text-decoration-none"
                  >{{ tr.customer.name }}</RouterLink
                >
              </dd>
              <dt>{{ t("payments.view.method") }}</dt>
              <dd>
                <MethodLine :way="way" />
                <span v-if="expires" class="d-block small text-body-secondary">{{
                  t("payments.tryView.expires", { date: expires })
                }}</span>
              </dd>
              <dt>{{ t("payments.view.when") }}</dt>
              <dd>{{ dayYearAndTime(tr.at) }}</dd>
              <dt>{{ t("payments.view.how") }}</dt>
              <dd>{{ how }}</dd>
              <template v-if="tr.code">
                <dt>{{ providerName }}</dt>
                <dd>
                  <span class="font-monospace small text-break">{{ tr.code }}</span>
                </dd>
              </template>
              <dt>{{ t("payments.view.receipt") }}</dt>
              <dd>{{ t("payments.view.noReceipt") }}</dd>
            </dl>
          </div>
        </div>
        <div v-if="(tr.latest && tr.next) || items.length" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.trail") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="bc-tl">
              <li v-if="tr.latest && tr.next" class="accent">
                {{ t("autopayTries.next", { n: tr.attempt + 1, of: tr.of })
                }}<span class="when">{{ calendarDay(tr.next) }}</span>
              </li>
              <template v-for="(item, i) in items" :key="i">
                <li v-if="'event' in item" :class="eventLine(item.event).tone">
                  <I18nT :keypath="eventLine(item.event).keypath" scope="global">
                    <template #provider>{{ eventWords.provider(item.event.provider) }}</template>
                    <template #type
                      ><RouterLink
                        v-if="session.can('records.read')"
                        :to="{ name: 'admin-payment-events', params: { event: item.event.event } }"
                        >{{ item.event.type }}</RouterLink
                      ><template v-else>{{ item.event.type }}</template></template
                    > </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else>
                  {{ emailed(item.who) }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
              </template>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
