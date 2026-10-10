<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { statementPDF } from "@/features/portal-invoices/api";
import { creditNotePDF, getPayments, spendCredit } from "@/features/portal-payments/api";
import PortalPaymentTable from "@/features/portal-payments/components/PortalPaymentTable.vue";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { longDay } from "@/utils/dates";
import { bankName, cardName } from "@/utils/methodNames";
import { money } from "@/utils/money";

// The customer's payments in the portal, as the drawing's portal-payments has them: under the head, what they paid
// this year, card fees in, as they saw it go, and in how many payments; how many of those autopay made ("By autopay, 12
// of 12"), with the card or bank account it charges; and what their card fees came to, with a link to adding a bank
// account, which has none; then the Payments card, with the statement of their account a click away, listing every
// payment whose money came in, the latest first, each with its receipt.
//
// By autopay is for a customer autopay has a part in: on, paused for want of a card or bank account, which it says, or
// off having made a payment this year, which it says too; the others are not drawn, and have no figure for it. Card
// fees is for a customer who paid any this year, the business adding none being a figure of nothing; its link is there
// while a bank account can be added, autopay does not charge one already, and a card still costs them a fee, which it
// does not once their fees are waived; for a person whose role does not keep the payment methods, it is the words
// alone.
//
// A customer with account credit has the drawing's Credit card above the payments: how much, where it came from, and
// what using it on their invoice owed that is due first would do, with the button that does it. The drawing draws
// that state without the figure over the payments; it stays where it is on every other customer's page. Credit comes
// from a credit note, which the card names as drawn, by its number, the day it was issued and why, with Credit note
// beside Use it, which opens its PDF; or from what a payment brought beyond its invoices, which it names by the
// payment's receipt and the day it came in; and several, by their numbers. Using it pays as much of the invoice as it
// can, which a toast says, and the page and the account card are read again; staff viewing the portal as the customer
// find the button off, as the server would refuse it. With no invoice that can take any, the card says it comes off
// the next one on its own, as it does when that is sent.
//
// A customer who has paid nothing yet is told their payments will show here.
const { t, locale } = useI18n();
const session = usePortalSessionStore();
const account = usePortalAccountStore();
const toasts = useToastsStore();

const load = useLoad(() => getPayments());
onMounted(load.load);
const paying = computed(() => load.data.value);
const viewing = computed(() => session.me?.viewing != null);

// This year's figure in the customer's own currency, and a line for each other they paid in, as admin's tiles do.
const tile = computed(() => {
  const p = paying.value!;
  const [first, ...rest] = p.paid_this_year;
  return {
    label: t("portalPayments.paidThisYear"),
    icon: "cash-coin",
    value: first ? money(first.amount, first.currency, locale.value) : "",
    sub: t("portalPayments.count", { n: p.this_year }, p.this_year),
    extra: rest.map((s) => `+ ${money(s.amount, s.currency, locale.value)}`),
  };
});

// By autopay: how many of this year's payments autopay made, of how many, and under it the card or bank account it
// charges, or that it is paused or off; null for a customer autopay has had no part in this year, as above.
const byAutopay = computed(() => {
  const p = paying.value!;
  const a = account.autopay;
  const m = a?.method;
  let sub: string;
  if (a?.status === "on" && m) {
    sub = m.method === "bank_account" ? bankName(m.bank, m.last4) : cardName(m.brand, m.last4);
  } else if (a?.status === "paused") {
    sub = t("portalPayments.autopayPaused");
  } else if (p.autopay_this_year > 0) {
    sub = t("portalPayments.autopayOff");
  } else {
    return null;
  }
  return {
    label: t("portalPayments.byAutopay"),
    icon: "arrow-repeat",
    value: t("portalPayments.autopayOf", { n: p.autopay_this_year, of: p.this_year }),
    sub,
  };
});

// Card fees: what they came to this year in the customer's own currency, and a line for each other one, as the paid
// figure has; null while none were paid. bank is whether to link to adding a bank account, which has none, while a
// card costs a fee.
const fees = computed(() => {
  const [first, ...rest] = paying.value!.fees_this_year;
  if (!first || (first.amount <= 0 && rest.length === 0)) {
    return null;
  }
  const a = account.autopay;
  const fee = account.offer?.card_fee;
  return {
    label: t("portalPayments.cardFees"),
    icon: "credit-card",
    value: money(first.amount, first.currency, locale.value),
    extra: rest.map((s) => `+ ${money(s.amount, s.currency, locale.value)}`),
    bank:
      !!account.offer?.methods.includes("bank_account") &&
      a?.method?.method !== "bank_account" &&
      !!fee &&
      (fee.percent > 0 || fee.fixed > 0),
  };
});

// The customer's account credit, null when they have none.
const credit = computed(() => paying.value?.credit ?? null);
const amount = (minor: number): string => money(minor, credit.value!.currency, locale.value);
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);

// Where the credit came from, under its figure: the one payment it was left over from, by its receipt and the day it
// came in, or each payment's receipt when there are several.
const from = computed(() => {
  const c = credit.value!;
  const [first] = c.from;
  if (c.from.length === 1 && first!.credit_note) {
    return t("portalPayments.creditFromNote", {
      number: first!.credit_note,
      day: longDay(first!.issued_on),
      reason: first!.reason.replace(/\.$/, ""),
    });
  }
  if (notes.value.length > 0) {
    const named = c.from.map((f) =>
      f.credit_note ? t("portalPayments.creditNoteNamed", { number: f.credit_note }) : f.receipt,
    );
    return t("portalPayments.creditFromMixed", { from: and(named) });
  }
  return c.from.length === 1
    ? t("portalPayments.creditFromOne", { receipt: first!.receipt, day: longDay(first!.received_on) })
    : t("portalPayments.creditFromSeveral", { receipts: and(c.from.map((p) => p.receipt)) });
});
// The credit notes that gave the credit, each of which the card opens as its PDF.
const notes = computed(() => (credit.value?.from ?? []).filter((f) => f.credit_note).map((f) => f.credit_note));

// What using it on the invoice it can go on would do: pay that in full with some left for a later invoice, as the
// drawing has it, pay it in full exactly, or pay part of it; with no invoice to use it on, that it comes off the next.
const offer = computed(() => {
  const c = credit.value!;
  const inv = c.use_on;
  if (!inv) {
    return t("portalPayments.creditNext");
  }
  const day = longDay(inv.due_on);
  if (c.amount > inv.payable) {
    return t("portalPayments.creditPaysWithRest", {
      number: inv.number,
      day,
      pays: amount(inv.payable),
      rest: amount(c.amount - inv.payable),
    });
  }
  return c.amount === inv.payable
    ? t("portalPayments.creditPaysAll", { number: inv.number, day })
    : t("portalPayments.creditPaysPart", {
        number: inv.number,
        day,
        pays: amount(c.amount),
        owed: amount(inv.payable),
      });
});

// use spends the credit on the invoice offered, once at a time, says what came of it, and reads the page and the
// account card again either way: one refused may have been because they changed meanwhile.
const using = ref(false);
async function use(): Promise<void> {
  const inv = credit.value?.use_on;
  if (!inv || using.value || viewing.value) {
    return;
  }
  using.value = true;
  try {
    const done = await spendCredit(inv.number);
    toasts.success(
      done.balance === 0
        ? t("portalPayments.creditUsedAll", { number: done.number })
        : t("portalPayments.creditUsedPart", {
            amount: money(done.used, done.currency, locale.value),
            number: done.number,
          }),
    );
  } catch (e) {
    toasts.error(errorMessage(e));
  }
  await Promise.all([load.load(), account.load()]);
  using.value = false;
}
</script>

<template>
  <PageHead :title="t('portalPayments.title')" :sub="t('portalPayments.sub')" />
  <div v-if="load.error.value && !paying" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="paying">
    <div class="row g-3 mb-4">
      <div class="col-sm-6 col-lg-4">
        <KpiTile v-bind="tile" />
      </div>
      <div v-if="byAutopay" class="col-sm-6 col-lg-4">
        <KpiTile v-bind="byAutopay" />
      </div>
      <div v-if="fees" class="col-sm-6 col-lg-4">
        <KpiTile :label="fees.label" :icon="fees.icon" :value="fees.value" :extra="fees.extra">
          <template v-if="fees.bank" #sub>
            <RouterLink v-if="session.can('methods')" :to="{ name: 'portal-methods', query: { add: 'bank' } }">{{
              t("portalPayments.bankHasNone")
            }}</RouterLink>
            <template v-else>{{ t("portalPayments.bankHasNone") }}</template>
          </template>
        </KpiTile>
      </div>
    </div>
    <div class="vstack gap-4">
      <div v-if="credit" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalPayments.credit") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <div class="row g-4 align-items-center">
            <div class="col-md-5">
              <div class="bc-label">{{ t("portalPayments.creditLabel") }}</div>
              <div class="bc-figure-plain">{{ amount(credit.amount) }}</div>
              <p class="small text-body-secondary mt-1 mb-0">{{ from }}</p>
            </div>
            <div class="col-md-7">
              <p :class="credit.use_on || notes.length > 0 ? 'mb-3' : 'mb-0'">{{ offer }}</p>
              <div v-if="credit.use_on || notes.length > 0" class="d-flex flex-wrap gap-2">
                <button
                  v-if="credit.use_on"
                  type="button"
                  class="btn btn-primary"
                  :disabled="viewing || using"
                  @click="use"
                >
                  {{ t("portalPayments.useOn", { number: credit.use_on.number }) }}
                </button>
                <a
                  v-for="n in notes"
                  :key="n"
                  :href="creditNotePDF(n)"
                  target="_blank"
                  rel="noopener"
                  class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i
                  >{{
                    notes.length === 1
                      ? t("portalPayments.creditNote")
                      : t("portalPayments.creditNoteNumbered", { number: n })
                  }}
                </a>
              </div>
            </div>
          </div>
        </div>
      </div>
      <div class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalPayments.list") }}</h2>
            <p class="bc-sub">{{ t("portalPayments.listSub") }}</p>
          </div>
          <div class="bc-acts">
            <a
              :href="statementPDF()"
              target="_blank"
              rel="noopener"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
            >
              <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalPayments.statement") }}
            </a>
          </div>
        </div>
        <PortalPaymentTable :payments="paying.payments" :empty="t('portalPayments.none')" />
      </div>
    </div>
  </template>
</template>
