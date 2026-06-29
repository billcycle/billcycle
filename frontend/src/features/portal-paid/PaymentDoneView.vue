<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getPaid } from "@/features/portal-paid/api";
import { receiptPDF } from "@/features/portal-payments/api";
import { longDayAndTime, weekdayAndDay } from "@/utils/dates";
import { feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";

// The page a customer lands on after paying online, at /paid/{number}, as the drawing's payment-done has it for a card:
// a bare page with one wide card, saying the payment was received; what was charged in all, to which card and when;
// a line for each invoice it paid, the fee's line and the total, as the Pay page's summary said them before paying;
// where the receipt went; and Download receipt and Back to your account.
//
// A bank payment only starts here, and the page says so as the drawing's bank state has it: on its way, from which
// bank, with no fee, and when it should clear, in an alert; no receipt goes until it clears, so Back to your account is
// all it offers. Once it has cleared, it is received as a card's is, from its bank.
//
// One from a PayPal account is received as a card's is, as the drawing's PayPal state has it: paid with PayPal, from
// the account PayPal named, with PayPal's fee on its line.
//
// A customer whose processing fees are waived paid none, and the page has no fee's line for them, as their receipt has
// none.
//
// A part payment, which the drawing does not draw here, says it went towards the invoices rather than that they are
// paid. A payment that went to no invoice has no receipt to send, and says nothing of one. A payment the customer did
// not make online is the not-found page, at the address asked for, as one of anybody else's is, and so is a bank
// payment the bank returned, which paid nothing.
const { t, locale } = useI18n();
const words = usePaymentWords();
const route = useRoute();
const router = useRouter();

const number = computed(() => String(route.params.number ?? ""));

const load = useLoad(async () => {
  try {
    return await getPaid(number.value);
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
const p = computed(() => load.data.value);
watch(
  number,
  (now) => {
    if (now) {
      void load.load();
    }
  },
  { immediate: true },
);
const byBank = computed(() => p.value?.method === "bank_account");
const payPal = computed(() => p.value?.method === "paypal");
const clearing = computed(() => byBank.value && p.value?.status === "pending");
const title = computed(() => (clearing.value ? t("paymentDone.onItsWay") : t("paymentDone.title")));
usePageTitle(() => (p.value ? title.value : ""));

const say = (minor: number) => money(minor, p.value?.currency ?? "USD", locale.value);
const paidInFull = computed(() => !!p.value && p.value.invoices.every((i) => i.balance === 0));
const sub = computed(() => {
  const n = p.value?.invoices.length ?? 0;
  return paidInFull.value ? t("paymentDone.paid", n) : t("paymentDone.part", n);
});
const feeOn = computed(() => !!p.value && (p.value.fee_percent > 0 || p.value.fee_fixed > 0));
const feeLine = computed(() => {
  if (byBank.value) {
    return t("paymentDone.bankLine");
  }
  const terms =
    p.value && feeOn.value ? feeTerms(p.value.fee_percent, p.value.fee_fixed, p.value.currency, locale.value) : "";
  if (payPal.value) {
    return terms ? t("portalPay.payPalFeeLine", { fee: terms }) : t("portalPay.methods.paypal");
  }
  return terms ? t("portalPay.feeLine", { fee: terms }) : t("portalPay.methods.card");
});
// How it was paid, and when: from the bank account, with PayPal from the account PayPal named, or charged to the card.
const how = computed(() => {
  const x = p.value!;
  const when = longDayAndTime(x.paid_at);
  if (payPal.value) {
    return x.payer_email
      ? t("paymentDone.paidWithPayPal", { payer: x.payer_email, when })
      : t("paymentDone.paidWithPayPalNoPayer", { when });
  }
  return byBank.value
    ? t("paymentDone.from", { bank: words.bank(x.bank, x.last4), when })
    : t("paymentDone.charged", { card: words.card(x.card, x.last4), when });
});
</script>

<template>
  <BarePage>
    <div v-if="p" class="card bc-bare-card wide">
      <div class="card-body">
        <EntryHead
          v-if="clearing"
          icon="hourglass-split"
          tone="primary"
          :title="title"
          :sub="t('paymentDone.started')"
        />
        <EntryHead v-else icon="check-lg" tone="success" :title="title" :sub="sub" />
        <div class="text-center mb-3">
          <div class="bc-figure">{{ say(p.amount + p.fee) }}</div>
          <p class="small text-body-secondary mt-1 mb-0" :class="{ 'text-break': payPal }">{{ how }}</p>
        </div>
        <div v-for="inv in p.invoices" :key="inv.number" class="bc-row-line">
          <span class="text-body-secondary">
            <template v-if="inv.title"
              ><span class="text-nowrap">{{ inv.number }}</span> · {{ inv.title }}</template
            >
            <span v-else class="text-nowrap">{{ inv.number }}</span>
          </span>
          <span class="text-end">{{ say(inv.amount) }}</span>
        </div>
        <div v-if="p.fee > 0 || !p.fees_off" class="bc-row-line">
          <span class="text-body-secondary">{{ feeLine }}</span>
          <span class="text-end">{{ p.fee > 0 ? say(p.fee) : t("portalPay.noFeeLine") }}</span>
        </div>
        <div class="bc-row-line">
          <span class="text-body-secondary"
            ><b>{{ t("portalPay.total") }}</b></span
          >
          <span class="text-end"
            ><b>{{ say(p.amount + p.fee) }}</b></span
          >
        </div>
        <div
          v-if="clearing && p.clears_on"
          class="alert alert-info small d-flex gap-2 align-items-start mt-3 mb-0"
          role="note"
        >
          <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            {{ t("paymentDone.clears", { day: weekdayAndDay(p.clears_on) }, p.invoices.length) }}
          </div>
        </div>
        <p v-if="p.receipt_to.length" class="small text-body-secondary d-flex gap-2 mt-3 mb-0">
          <i class="bi bi-envelope-check flex-none mt-1" aria-hidden="true"></i>
          <span class="text-break">{{
            t("paymentDone.receiptTo", { receipt: p.receipt, to: words.toWhom(p.receipt_to) })
          }}</span>
        </p>
        <div class="d-grid gap-2 mt-4">
          <a
            v-if="p.invoices.length && !clearing"
            :href="receiptPDF(p.number)"
            class="btn btn-primary d-inline-flex align-items-center justify-content-center gap-2"
          >
            <i class="bi bi-download" aria-hidden="true"></i>{{ t("paymentDone.download") }}
          </a>
          <RouterLink
            :to="{ name: 'portal-home' }"
            class="btn"
            :class="p.invoices.length && !clearing ? 'btn-outline-secondary' : 'btn-primary'"
            >{{ t("paymentDone.back") }}</RouterLink
          >
        </div>
      </div>
    </div>
    <div v-else-if="load.error.value" class="card bc-bare-card">
      <div class="card-body">
        <div class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
          <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
            {{ t("portal.tryAgain") }}
          </button>
        </div>
      </div>
    </div>
  </BarePage>
</template>
