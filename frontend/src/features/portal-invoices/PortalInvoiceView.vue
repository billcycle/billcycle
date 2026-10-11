<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { stamped } from "@/features/invoices/paid";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getInvoice, invoicePDF } from "@/features/portal-invoices/api";
import { receiptPDF } from "@/features/portal-payments/api";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay, dayAndYear, daysApart, fromToday, longDay, monthAndYear, monthDay } from "@/utils/dates";
import { cardFee, feeName, feeTerms, payPalFee } from "@/utils/fees";
import { every } from "@/utils/ways";

// One of the customer's invoices in the portal, as the drawing's portal-invoice has it in layout B: back to the
// invoices; the number with where it stands, what it is for, with the month of the run that made one a subscription
// issued ("Managed IT & website care, January 2027"), and when it was sent; a box across the top with what is
// owed and by when, or how many days late it is, and Download PDF; the invoice as it was sent, as its PDF prints; and the
// other invoices open, each opening its own page.
//
// Once payments have paid some of it, it is badged Part paid beside where it stands, and the box says what is left,
// how much of what it came to is paid, with a bar of it, and when it is due, and lists each payment so far: the day,
// how, and how much of it went here. Paid in full, the box says what it came to and the day it was paid; by one
// payment, as the drawing has it, how it was paid and its receipt too, with Download receipt first, and by several,
// each payment as part paid lists them, their receipts being on Payments.
//
// What the customer's account credit paid is told as credit, on the day it was applied: the payment it was left over
// from paid this invoice nothing as it came, and its receipt does not name it, so credit offers no receipt here.
//
// While a bank payment is clearing towards it, it keeps where it stands and its whole balance until the bank answers,
// and the box says how much is clearing and that nothing more is due, or what is still due beside it, which is all
// that Pay offers.
//
// Once it can be paid online, Pay, saying what is owed of it, opens the Pay page with only this invoice ticked. Owed and
// not paid yet, the box says what it comes to by each way offered, while a card or PayPal costs more; part paid, the
// least part that may be paid, while parts may be. Paid by card or with PayPal, it says the fee charged and what was
// paid in all, as the receipt does, when the payment paid this invoice alone: one that paid others too charged its fee
// for them all. The
// other invoices open sit under the sheet (Still to pay, once this one is paid), with one button to pay them, this one
// too while it is owed, as the drawing words it: Pay both for two, Pay all for more.
//
// Paid by autopay, as the drawing has it, the day it was paid is said to be by autopay, and a line under the box says
// when autopay paid it (the day it was sent, on its due date, or later, after a try was declined) and where the receipt
// went, with Manage autopay, which opens the subscription that issued it, or the subscriptions for one made by hand.
//
// One made by hand, and not put on autopay, says under the box while it is owed and the customer's autopay is on that
// autopay pays their subscription invoices only, so this one waits for them, as the drawing's due invoice does.
//
// With late fees standing and nothing paid yet, the box says, as the drawing's overdue invoice does, what the invoice
// came to, each fee with the day it was added, and the balance due, in place of what paying costs each way. While it is
// overdue, a line under the box warns of the fee it takes next if it stays unpaid, and the day, with the business's
// phone for questions while it has one: "another" once a fee stands. An invoice the customer does not have (a void one
// is no longer theirs to see) is the not-found page, at the address asked for.
//
// What the person's role at the customer does not allow is left out (services/portal/roles.go): Pay, for a role that
// does not pay, as the frame then has nothing to offer; the receipt, for one that does not see payments; and Manage
// autopay, for one that does not manage it, the line still saying what autopay did.
const { t, te, locale } = useI18n();
const payWords = usePaymentWords();
const route = useRoute();
const router = useRouter();
const account = usePortalAccountStore();
const session = usePortalSessionStore();
const business = useBusinessStore();
const words = useInvoiceWords();

const number = computed(() => String(route.params.number ?? ""));

const invoice = useLoad(async () => {
  try {
    return await getInvoice(number.value);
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
const inv = computed(() => invoice.data.value);

// The invoice is read again when the address names another, as it does when one is opened from Also open.
watch(
  number,
  (now) => {
    if (now) {
      void invoice.load();
    }
  },
  { immediate: true },
);

usePageTitle(() => (inv.value ? t("portalInvoice.title", { number: inv.value.number }) : ""));

const late = computed(() =>
  inv.value?.status === "overdue" ? Math.max(1, daysApart(inv.value.due_on, inv.value.today)) : 0,
);
const paid = computed(() => inv.value?.status === "paid");
// Part paid is any invoice still owed that payments have paid some of, overdue or not, as the portal's drawing badges it.
const part = computed(() => !!inv.value && inv.value.amount_paid > 0 && inv.value.balance > 0);
// The box's label: what is left of one part paid is its balance due, late or not, as the drawing has it, under which
// the line says how late.
const label = computed(() =>
  paid.value
    ? t("portalInvoice.paid")
    : part.value
      ? t("portalInvoice.balanceDue")
      : late.value
        ? t("portalInvoice.overdue")
        : t("portalInvoice.amountDue"),
);
const alarmed = computed(() => late.value > 0 && !part.value);

const sub = computed(() => {
  const i = inv.value!;
  const day = dayAndYear(i.sent_on);
  const month = i.run_on ? monthAndYear(i.run_on, "long") : "";
  const title = i.title && month ? t("portalInvoice.titleMonth", { title: i.title, month }) : i.title || month;
  return title ? t("portalInvoice.sub", { title, day }) : t("portalInvoice.subUntitled", { day });
});

// The one payment that paid it in full, which the box tells as the drawing does; none while it is owed, or was paid by
// several.
const single = computed(() => (paid.value && inv.value?.payments.length === 1 ? inv.value.payments[0]! : null));

// Whether this invoice can be paid online now, which offers Pay, and what the ways to pay cost; and what can be paid of
// it, which leaves out what bank payments are clearing.
const payable = computed(() => !!inv.value && inv.value.balance > 0 && account.payableInvoice(inv.value.number));
// payOff is whether the page says whom to write to where Pay would be, as Settings › Customer portal has paying turned
// off: for a person whose role pays, while the invoice is owed.
const payOff = computed(() => !!inv.value && inv.value.balance > 0 && !business.portal.pay && session.can("pay"));
const offer = computed(() => account.offer);
const toPay = computed(() => (inv.value ? Math.max(inv.value.balance - inv.value.clearing, 0) : 0));

// What paying what is owed comes to by each way the customer can pay now, in the order the server lists them, as every
// list of them has it (card, PayPal, bank account), while one costs more than another, as the drawing's due invoice has
// it: "By card, with the 3% fee … $2,407.42", "By PayPal, with the 3.5% fee … $2,419.11", "By bank account, no fee …
// $2,337.30". With no fee, every way comes to what is owed, which the figure already says.
const ways = computed((): [string, string][] => {
  const o = offer.value;
  const i = inv.value!;
  if (!payable.value || !o) {
    return [];
  }
  const fees: Record<string, [number, number]> = {
    card: [o.card_fee.percent, o.card_fee.fixed],
    paypal: [o.paypal_fee.percent, o.paypal_fee.fixed],
  };
  const out: [string, string][] = [];
  let costlier = false;
  for (const way of account.ways) {
    const [percent, fixed] = fees[way] ?? [0, 0];
    const fee = way === "paypal" ? payPalFee(percent, fixed, toPay.value) : cardFee(percent, fixed, toPay.value);
    costlier ||= fee > 0;
    const terms = feeTerms(percent, fixed, i.currency, locale.value);
    out.push([
      fee > 0 ? t(`portalInvoice.byFee.${way}`, { fee: terms }) : t(`portalInvoice.byNoFee.${way}`),
      amount(toPay.value + fee, i.currency),
    ]);
  }
  return costlier ? out : [];
});

// The box's lines with late fees standing and nothing paid: what the invoice came to as it was sent, each fee by the day
// it was added, and, set in bold, the balance due.
const feeLines = computed((): Fact[] => {
  const i = inv.value!;
  const fees = i.late_fees.reduce((sum, f) => sum + f.total, 0);
  return [
    [t("portalInvoice.invoice"), amount(i.total - fees, i.currency)],
    ...i.late_fees.map((f): Fact => [
      t("portalInvoice.lateFee", { day: monthDay(f.added_on) }),
      amount(f.total, i.currency),
    ]),
    [t("portalInvoice.balanceDue"), amount(i.balance, i.currency), true],
  ];
});

// What the box lists beside the figure: how the one payment that paid it came, and its receipt, with the card fee and
// what was charged in all for a card's, the fee by its terms, or alone where it kept none (feeName); or each payment so
// far, by its day and how, with how much of it went here; or, with nothing paid yet, the late fees standing, or else
// what paying comes to by each way. A line set in bold says so.
type Fact = [string, string, boolean?];
const facts = computed((): Fact[] => {
  const i = inv.value!;
  const one = single.value;
  if (one?.credit) {
    return [[t("portalInvoice.paidWith"), t("portalInvoice.accountCredit")]];
  }
  if (one?.method === "card") {
    const out: [string, string][] = [[t("portalInvoice.chargedTo"), payWords.how(one)]];
    if (one.fee > 0) {
      out.push(
        [
          feeName("portalInvoice.cardFee", one.fee_percent, one.fee_fixed, i.currency, locale.value),
          amount(one.fee, i.currency),
        ],
        [t("portalInvoice.chargedInAll"), amount(one.amount + one.fee, i.currency)],
      );
    }
    return [...out, [t("portalInvoice.receipt"), one.receipt]];
  }
  // Paid with PayPal, the fee is PayPal's, and nothing was charged to a card: "PayPal fee, 3.5% … $21.00", "Paid in
  // all … $621.00".
  if (one?.method === "paypal" && one.fee > 0) {
    return [
      [t("portalInvoice.paidWith"), payWords.how(one)],
      [
        feeName("portalInvoice.payPalFee", one.fee_percent, one.fee_fixed, i.currency, locale.value),
        amount(one.fee, i.currency),
      ],
      [t("portalInvoice.paidInAll"), amount(one.amount + one.fee, i.currency)],
      [t("portalInvoice.receipt"), one.receipt],
    ];
  }
  if (one) {
    return [
      [t("portalInvoice.paidWith"), payWords.how(one)],
      [t("portalInvoice.receipt"), one.receipt],
    ];
  }
  if (i.payments.length === 0) {
    return i.late_fees.length > 0 ? feeLines.value : ways.value;
  }
  return i.payments.map((p) => [
    p.credit
      ? t("portalInvoice.paidFromCredit", { day: calendarDay(p.applied_on) })
      : t("portalInvoice.paidOn", { day: calendarDay(p.received_on), how: payWords.how(p) }),
    amount(p.amount, i.currency),
  ]);
});

// The lines under the box: what a bank payment is clearing, and what is still due beside it; and, part paid, the least
// part that may be paid, while parts may be paid online.
const clearing = computed(() => {
  const i = inv.value;
  if (!i || i.clearing <= 0 || paid.value) {
    return "";
  }
  const clearing = amount(i.clearing, i.currency);
  return toPay.value > 0
    ? t("portal.clearingPart", { amount: clearing, rest: amount(toPay.value, i.currency) })
    : t("portal.clearingAll", { amount: clearing });
});
const least = computed(() =>
  part.value && payable.value && offer.value && offer.value.least > 0
    ? t("portalInvoice.partLeast", { amount: amount(offer.value.least, inv.value!.currency) })
    : "",
);
// The line warning of the next late fee while the invoice is overdue, and whom to ask, when the business has a phone.
const nextFee = computed(() => {
  const i = inv.value;
  if (!i?.next_fee || !late.value) {
    return "";
  }
  const said = { day: longDay(i.next_fee.on), amount: amount(i.next_fee.amount, i.currency) };
  const warning = i.late_fees.length > 0 ? t("portalInvoice.nextFee", said) : t("portalInvoice.firstFee", said);
  const phone = business.facts?.phone;
  return phone ? `${warning} ${t("portalInvoice.feeQuestions", { phone })}` : warning;
});
// waits is whether to say that autopay leaves this one for the customer to pay: it is owed, it is not one autopay is
// for, and their autopay is on with a card or bank account.
const waits = computed(() => {
  const a = account.autopay;
  return !!inv.value && inv.value.balance > 0 && !inv.value.for_autopay && a?.status === "on" && !!a.method;
});

const line = computed(() => {
  const i = inv.value!;
  if (paid.value) {
    if (!i.paid_on) {
      return "";
    }
    const day = longDay(i.paid_on);
    const one = single.value;
    const how = one ? `portalInvoice.paidBy.${one.credit ? "credit" : one.autopay ? "autopay" : one.method}` : "";
    return how && te(how) ? t(how, { day }) : day;
  }
  const day = longDay(i.due_on);
  if (part.value) {
    const sums = { paid: amount(i.amount_paid, i.currency), total: amount(i.total, i.currency), day };
    return late.value ? t("portalInvoice.partLate", sums) : t("portalInvoice.partDue", sums);
  }
  return late.value
    ? t("portalInvoice.wasDue", { day, n: late.value }, late.value)
    : t("portalInvoice.due", { day, when: fromToday(i.due_on, i.today) });
});

// The line under the box of one autopay paid in full: when it paid, and where the receipt went, when it went anywhere.
const autopaid = computed(() => {
  const i = inv.value;
  const one = single.value;
  if (!i || !one?.autopay) {
    return "";
  }
  const to = every(one.receipt_to);
  if (one.received_on === i.sent_on) {
    return to ? t("portalInvoice.autopaidSent", { to }) : t("portalInvoice.autopaidSentAlone");
  }
  if (one.received_on === i.due_on) {
    return to ? t("portalInvoice.autopaidDue", { to }) : t("portalInvoice.autopaidDueAlone");
  }
  return to ? t("portalInvoice.autopaidLater", { to }) : t("portalInvoice.autopaidLaterAlone");
});
// Where autopay is managed: on the page of the subscription that issued the invoice, or, for one made by hand, from the
// subscriptions.
const manage = computed((): RouteLocationRaw =>
  inv.value?.subscription != null
    ? { name: "portal-subscription", params: { id: inv.value.subscription } }
    : { name: "portal-subscriptions" },
);

// The other invoices open, from where the customer stands, which the frame has asked for.
const others = computed(() => (account.overview?.open ?? []).filter((o) => o.number !== number.value));

// The one button over them, which pays every invoice that can be paid online, this one too while it is owed: "Pay
// both, $4,294.80" for two, "Pay all 3, $5,250.00" for more, and "Pay $1,957.50" for one other once this is paid.
const payOthers = computed(() => {
  const o = offer.value;
  if (!account.payable || !o || !o.invoices.some((i) => i.number !== number.value)) {
    return "";
  }
  const n = o.invoices.length;
  const sum = amount(o.owed, o.currency);
  return n === 1
    ? t("portalInvoice.payOne", { amount: sum })
    : n === 2
      ? t("portalInvoice.payBoth", { amount: sum })
      : t("portalInvoice.payAll", { n, amount: sum });
});

const amount = (minor: number, currency: string): string => words.amount(minor, currency);
</script>

<template>
  <div class="mb-2">
    <RouterLink
      :to="{ name: 'portal-invoices' }"
      class="small fw-semibold link-secondary text-decoration-none d-inline-flex align-items-center gap-1"
    >
      <i class="bi bi-arrow-left" aria-hidden="true"></i>{{ t("portalInvoice.back") }}
    </RouterLink>
  </div>
  <div v-if="invoice.error.value" class="alert alert-danger" role="alert">{{ invoice.error.value }}</div>
  <template v-if="inv">
    <PageHead :title="inv.number" :sub="sub">
      <template #title>
        <span class="text-nowrap">{{ inv.number }}</span>
        <StatusBadge :status="stamped(inv.status)">{{ words.status(inv.status) }}</StatusBadge>
        <StatusBadge v-if="part" status="due">{{ words.status("partial") }}</StatusBadge>
      </template>
    </PageHead>
    <div class="vstack gap-4">
      <div class="card">
        <div class="card-body">
          <div class="row g-4 align-items-center">
            <div class="col-md-4">
              <div class="bc-label" :class="{ 'text-danger': alarmed }">{{ label }}</div>
              <div class="bc-figure-plain">{{ amount(paid ? inv.total : inv.balance, inv.currency) }}</div>
              <div
                v-if="part"
                class="progress mt-2"
                role="progressbar"
                style="height: 6px"
                :aria-label="t('portalInvoice.paidPart')"
                :aria-valuenow="inv.amount_paid"
                aria-valuemin="0"
                :aria-valuemax="inv.total"
              >
                <div
                  class="progress-bar bg-success"
                  :style="{ width: `${(inv.amount_paid * 100) / inv.total}%` }"
                ></div>
              </div>
              <p
                class="small mb-0"
                :class="[part ? 'mt-2' : 'mt-1', alarmed ? 'text-danger fw-semibold' : 'text-body-secondary']"
              >
                {{ line }}
              </p>
            </div>
            <div v-if="facts.length > 0" class="col-md-5 order-2 order-md-1">
              <div v-for="[what, value, bold] in facts" :key="what" class="bc-row-line">
                <span class="text-body-secondary"
                  ><b v-if="bold">{{ what }}</b
                  ><template v-else>{{ what }}</template></span
                ><span class="text-end"
                  ><b v-if="bold">{{ value }}</b
                  ><template v-else>{{ value }}</template></span
                >
              </div>
            </div>
            <div class="col-md-3 ms-auto order-1 order-md-2">
              <div class="d-grid gap-2">
                <RouterLink
                  v-if="payable"
                  :to="{ name: 'portal-pay', query: { invoice: inv.number } }"
                  class="btn btn-primary"
                  >{{ t("portalInvoice.pay", { amount: amount(toPay, inv.currency) }) }}</RouterLink
                >
                <a
                  v-if="single && !single.credit && session.can('payments')"
                  :href="receiptPDF(single.number)"
                  class="btn btn-primary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-download" aria-hidden="true"></i>{{ t("portalInvoice.downloadReceipt") }}
                </a>
                <a
                  :href="invoicePDF(inv.number)"
                  class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalInvoice.pdf") }}
                </a>
              </div>
            </div>
          </div>
          <template v-if="clearing || least || autopaid || waits || nextFee || payOff">
            <hr class="my-3" />
            <PortalTurnedOff v-if="payOff" what="pay" class="mb-1" />
            <p v-if="autopaid" class="small text-body-secondary mb-0" data-test="autopaid">
              <i class="bi bi-arrow-repeat me-1" aria-hidden="true"></i>{{ autopaid
              }}<template v-if="session.can('methods')"
                >{{ " " }}<RouterLink :to="manage">{{ t("portalInvoice.manageAutopay") }}</RouterLink></template
              >
            </p>
            <p v-if="clearing" class="small text-body-secondary mb-0">
              <i class="bi bi-hourglass-split text-primary me-1" aria-hidden="true"></i>{{ clearing }}
            </p>
            <p v-if="least" class="small text-body-secondary mb-0" :class="{ 'mt-1': clearing }">
              <i class="bi bi-info-circle me-1" aria-hidden="true"></i>{{ least }}
            </p>
            <p v-if="waits" class="small text-body-secondary mb-0" :class="{ 'mt-1': clearing || least }">
              <i class="bi bi-info-circle me-1" aria-hidden="true"></i>{{ t("portalInvoice.autopayOnly") }}
            </p>
            <p
              v-if="nextFee"
              class="small text-body-secondary mb-0"
              :class="{ 'mt-1': clearing || least || waits }"
              data-test="next-fee"
            >
              <i class="bi bi-exclamation-circle me-1" aria-hidden="true"></i>{{ nextFee }}
            </p>
          </template>
        </div>
      </div>
      <InvoiceSheet
        :invoice="inv"
        :business="inv.sent_as.business"
        :customer="inv.sent_as.customer"
        :show-rates="inv.sent_as.show_rates"
        :foot-note="inv.sent_as.foot_note"
        :paying="inv.sent_as.paying"
        :fields="inv.sent_as.fields"
        :customer-fields="inv.sent_as.customer_fields"
      />
      <div v-if="others.length > 0" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ inv.balance > 0 ? t("portalInvoice.alsoOpen") : t("portalInvoice.stillToPay") }}</h2>
          </div>
          <div v-if="payOthers" class="bc-acts">
            <RouterLink :to="{ name: 'portal-pay' }" class="btn btn-sm btn-outline-secondary">{{
              payOthers
            }}</RouterLink>
          </div>
        </div>
        <div class="card-body">
          <ul class="list-group list-group-flush">
            <li v-for="o in others" :key="o.number" class="list-group-item d-flex align-items-center gap-3 px-0">
              <div class="flex-grow-1 min-w-0">
                <div class="fw-semibold text-nowrap">
                  <RouterLink
                    :to="{ name: 'portal-invoice', params: { number: o.number } }"
                    class="link-body-emphasis text-decoration-none"
                    >{{ o.number }}</RouterLink
                  >
                </div>
                <div class="small text-body-secondary">
                  {{
                    o.title
                      ? t("portalInvoice.alsoDue", { title: o.title, day: calendarDay(o.due_on) })
                      : t("portalInvoice.alsoDueUntitled", { day: calendarDay(o.due_on) })
                  }}
                </div>
              </div>
              <span class="fw-semibold bc-num">{{ amount(o.balance, o.currency) }}</span>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </template>
</template>
