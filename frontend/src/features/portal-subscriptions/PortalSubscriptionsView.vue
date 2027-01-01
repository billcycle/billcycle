<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { getAutopay, type Autopay } from "@/features/portal-autopay/api";
import { useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import { getSubscriptions, type PortalSubscription } from "@/features/portal-subscriptions/api";
import WaitingQuote from "@/features/portal-subscriptions/components/WaitingQuote.vue";
import { usePortalSubscriptionWords } from "@/features/portal-subscriptions/composables/usePortalSubscriptionWords";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { daysApart, fromToday, longDay } from "@/utils/dates";
import { cardFee, feeTerms, payPalFee } from "@/utils/fees";
import { every } from "@/utils/ways";

// The customer's subscriptions in the portal, as the drawing's portal-subscriptions has them in layout B: a card for
// each, with its name and where it stands, what it bills before tax and how often, and Manage, which opens its page;
// then under a rule, the day of its next invoice with what that will come to, tax in, and how far off it is; Autopay,
// on with the method it charges, off, or paused for want of one (not drawn), which an ended one has no need of, and
// off for one staff took off autopay, as its invoices are emailed to pay; and
// what its invoices issued this year have paid, with how many of them autopay paid ("12 invoices, all by autopay").
// Those that bill come first, then any paused, then those that ended, which have no more invoices to come. One whose
// runs wait (its customer paying in another currency now) has none for now. One the customer cancelled is badged so,
// and has no more invoices, by the day it ends, nor autopay to pay it.
//
// Under them, while autopay pays any of them with a card or bank account, How autopay works, in the drawing's four
// lines, as the business has autopay set: when it charges, with the email before each charge; what happens when a
// charge fails; the card fee, with the fee on the one subscription's next invoice when there is one, and a link to add
// a bank account, which has none, while autopay may charge one; and turning it off. It is not drawn for autopay off or
// paused, whose card already says what to do.
//
// What waits on later work is left out: the line about a quote waiting for an answer that would change the amount
// (quotes). A customer billed on no schedule is told it shows here when they are.
//
// A person whose role at the customer does not answer quotes sees no quote waiting, and one whose role does not keep
// the payment methods is told a bank account has no fee without the way to add one (services/portal/roles.go).
const { t, te, locale } = useI18n();
const words = usePortalSubscriptionWords();
const subWords = useSubscriptionWords();
const business = useBusinessStore();
const session = usePortalSessionStore();

// The page reads the subscriptions and autopay together.
const load = useLoad(async () => {
  const [list, autopay] = await Promise.all([getSubscriptions(), getAutopay()]);
  return { ...list, autopay };
});
onMounted(load.load);
const list = computed(() => load.data.value);
const autopayWords = useAutopayWords();

// off is the Autopay column of a subscription autopay does not pay.
const off = computed(() => ({
  icon: "bi-dash-circle text-body-secondary",
  said: t("portalSubscriptions.autopayOff"),
  sub: t("portalSubscriptions.autopayOffSub"),
}));
// autopay is the Autopay column: on, with the method it charges, off, or paused for want of one, saying why: its last
// try at an invoice was declined, it is kept from the method it charged, or its card or bank account is gone; autopayOf
// is a subscription's, which is off while it does not charge itself.
const autopay = computed(() => {
  const a = list.value?.autopay;
  if (a?.status === "on" && a.method) {
    return {
      icon: "bi-check-circle-fill text-success",
      said: t("portalSubscriptions.autopayOn"),
      sub: autopayWords.method(a.method),
    };
  }
  if (a?.status === "paused") {
    return {
      icon: "bi-exclamation-triangle-fill text-warning",
      said: t("portalSubscriptions.autopayPaused"),
      sub: a.gave_up
        ? t("portalSubscriptions.autopayPausedSubDeclined", { number: a.gave_up })
        : a.left_out
          ? t(`portalSubscriptions.autopayPausedSubLeftOut.${a.left_out}`)
          : t("portalSubscriptions.autopayPausedSub"),
    };
  }
  return off.value;
});
const autopayOf = (s: PortalSubscription) => (s.charge_itself ? autopay.value : off.value);

// nextAmount is what the next invoice comes to, and how far off it is: "$950.00, in 3 weeks".
const nextAmount = (s: PortalSubscription): string =>
  t("portalSubscriptions.nextAmount", {
    amount: words.amount(s.next!.total, s.currency),
    when: fromToday(s.next!.on, list.value!.today),
  });

const noNext = (s: PortalSubscription): string =>
  s.status === "ended" ? t("portalSubscriptions.noMore") : t("portalSubscriptions.noneForNow");

// paidCount is how many invoices were paid this year, and how many of them autopay paid: all, some, or none.
function paidCount(s: PortalSubscription): string {
  const { count: n, autopay: m } = s.paid;
  if (m > 0 && m === n) {
    return t("portalSubscriptions.paidAllAutopay", { n }, n);
  }
  return m > 0 ? t("portalSubscriptions.paidSomeAutopay", { n, m }) : t("portalSubscriptions.paidCount", { n }, n);
}

// The subscriptions autopay pays: those that charge themselves, and have more invoices to come.
const charged = computed(() =>
  (list.value?.subscriptions ?? []).filter(
    (s) => s.charge_itself && standing(s) !== "ended" && standing(s) !== "cancelled",
  ),
);

// when is How autopay works' first line: the day autopay charges, with the other day while the customer chooses, and
// the email before each charge. one is the only subscription autopay pays, whose day and terms it can name.
function when(a: Autopay, method: string, one: PortalSubscription | null): string {
  let at = t("portalSubscriptions.how.thatDay");
  if (a.charge_on === "due") {
    const days = one?.next ? daysApart(one.next.on, one.next.due_on) : 0;
    at =
      days > 0
        ? t("portalSubscriptions.how.onDueLater", { days: t("portalAutopay.days", { n: days }, days) })
        : t("portalSubscriptions.how.onDue");
  }
  const or = a.fixed
    ? ""
    : a.charge_on === "due"
      ? t("portalSubscriptions.how.orIssued")
      : t("portalSubscriptions.how.orDue");
  const monthly = !!one && one.every_unit === "months" && one.every_count === 1 && one.on_day > 0;
  const said = monthly
    ? t("portalSubscriptions.how.monthly", { day: subWords.ordinal(one.on_day), method, when: at, or })
    : t("portalSubscriptions.how.each", { method, when: at, or });
  const n = a.email_before;
  if (n <= 0) {
    return said;
  }
  const key = `portalSubscriptions.how.before.d${n}`;
  return `${said} ${te(key) ? t(key) : t("portalSubscriptions.how.beforeDays", { n })}`;
}

// failing is the second line: the days a declined charge is tried again, and whether the customer is emailed.
function failing(a: Autopay): string {
  if (a.retries.length === 0) {
    return a.email_failed ? t("portalSubscriptions.how.once") : t("portalSubscriptions.how.onceQuiet");
  }
  const last = a.retries[a.retries.length - 1]!;
  const days = t("portalSubscriptions.how.days", { list: every(a.retries.map(String)) }, last);
  return a.email_failed
    ? t("portalSubscriptions.how.retried", { days })
    : t("portalSubscriptions.how.retriedQuiet", { days });
}

// fee is the third line, while a card costs a fee: what it adds, on the one subscription's next invoice when there is
// one; or, paying by bank account, that it adds none. bank is whether to say a bank account has none, with the link
// that adds one, while autopay may charge one and pays with a card, or with a PayPal account, whose fee it says while
// PayPal has one.
function fee(a: Autopay, one: PortalSubscription | null): { said: string; bank: boolean } | null {
  if (a.method?.method === "paypal") {
    return payPalFeeLine(a, one);
  }
  const { percent, fixed } = a.card_fee;
  if (percent <= 0 && fixed <= 0) {
    return null;
  }
  const terms = feeTerms(percent, fixed, one?.currency ?? a.currency, locale.value);
  if (a.method?.method === "bank_account") {
    return { said: t("portalSubscriptions.how.bankFee", { terms }), bank: false };
  }
  const bank = a.kinds.includes("bank_account");
  if (!one?.next) {
    return { said: t("portalSubscriptions.how.feeAlone", { terms }), bank };
  }
  const amount = words.amount(cardFee(percent, fixed, one.next.total), one.currency);
  return { said: t("portalSubscriptions.how.fee", { terms, amount, per: subWords.per(one) }), bank };
}

// payPalFeeLine is fee's line for a PayPal account: what PayPal's fee adds, on the one subscription's next invoice when
// there is one.
function payPalFeeLine(a: Autopay, one: PortalSubscription | null): { said: string; bank: boolean } | null {
  const { percent, fixed } = a.paypal_fee;
  if (percent <= 0 && fixed <= 0) {
    return null;
  }
  const terms = feeTerms(percent, fixed, one?.currency ?? a.currency, locale.value);
  const bank = a.kinds.includes("bank_account");
  if (!one?.next) {
    return { said: t("portalSubscriptions.how.payPalFeeAlone", { terms }), bank };
  }
  const amount = words.amount(payPalFee(percent, fixed, one.next.total), one.currency);
  return { said: t("portalSubscriptions.how.payPalFee", { terms, amount, per: subWords.per(one) }), bank };
}

// how is How autopay works, while autopay pays a subscription with a method; null otherwise.
const how = computed(() => {
  const a = list.value?.autopay;
  const subs = charged.value;
  if (a?.status !== "on" || !a.method || subs.length === 0) {
    return null;
  }
  const one = subs.length === 1 ? subs[0]! : null;
  return { when: when(a, autopayWords.method(a.method), one), failing: failing(a), fee: fee(a, one) };
});
</script>

<template>
  <PageHead :title="t('portalSubscriptions.title')" :sub="list ? words.sub(list.subscriptions) : ''" />
  <div v-if="load.error.value && !list" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="list">
    <div v-if="list.subscriptions.length > 0" class="vstack gap-4">
      <template v-for="s in list.subscriptions" :key="s.id">
        <div class="card" data-test="subscription">
          <div class="card-body">
            <div class="d-flex flex-wrap align-items-start gap-3">
              <span class="bc-org lg d-none d-sm-inline-grid" aria-hidden="true"
                ><i class="bi bi-arrow-repeat"></i
              ></span>
              <div class="flex-grow-1 min-w-0">
                <div class="d-flex flex-wrap align-items-center gap-2">
                  <h2 class="h3 mb-0">{{ s.name }}</h2>
                  <StatusBadge :tone="words.tone(standing(s))">{{ words.status(standing(s)) }}</StatusBadge>
                </div>
                <div class="text-body-secondary mt-1">{{ words.line(s) }}</div>
              </div>
              <RouterLink :to="{ name: 'portal-subscription', params: { id: s.id } }" class="btn btn-primary"
                >{{ t("portalSubscriptions.manage")
                }}<span class="visually-hidden">{{ " " + s.name }}</span></RouterLink
              >
            </div>
            <div class="border-top mt-3 pt-3">
              <div class="row g-3">
                <div class="col-sm-4" data-test="next">
                  <div class="bc-label">{{ words.nextTitle(s) }}</div>
                  <template v-if="s.cancelled && s.status !== 'ended'">
                    <div class="fw-semibold">{{ t("portalSubscriptions.noMore") }}</div>
                    <div class="small text-body-secondary">
                      {{ t("portalSubscriptions.endsOn", { day: longDay(s.cancelled.ends_on) }) }}
                    </div>
                  </template>
                  <template v-else-if="s.next">
                    <div class="fw-semibold">{{ longDay(s.next.on) }}</div>
                    <div class="small text-body-secondary">{{ nextAmount(s) }}</div>
                  </template>
                  <div v-else class="fw-semibold">{{ noNext(s) }}</div>
                </div>
                <div v-if="standing(s) !== 'ended' && standing(s) !== 'cancelled'" class="col-sm-4" data-test="autopay">
                  <div class="bc-label">{{ t("portalSubscriptions.autopay") }}</div>
                  <div class="fw-semibold d-flex align-items-center gap-1">
                    <i class="bi" :class="autopayOf(s).icon" aria-hidden="true"></i>{{ autopayOf(s).said }}
                  </div>
                  <div class="small text-body-secondary">{{ autopayOf(s).sub }}</div>
                </div>
                <div class="col-sm-4" data-test="paid">
                  <div class="bc-label">{{ t("portalSubscriptions.paidThisYear") }}</div>
                  <div class="fw-semibold">{{ words.amount(s.paid.total, s.currency) }}</div>
                  <div class="small text-body-secondary">{{ paidCount(s) }}</div>
                </div>
              </div>
            </div>
          </div>
        </div>
        <template v-if="session.can('quotes')">
          <WaitingQuote v-for="q in s.waiting" :key="q.number" :quote="q" :amount="s.amount" :currency="s.currency" />
        </template>
      </template>
      <div v-if="how" class="card" data-test="how-autopay">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalSubscriptions.how.title") }}</h2>
          </div>
        </div>
        <div class="card-body">
          <ul class="list-unstyled d-grid gap-3 mb-0 small">
            <li class="d-flex gap-2">
              <i class="bi bi-envelope flex-none mt-1 text-primary" aria-hidden="true"></i><span>{{ how.when }}</span>
            </li>
            <li class="d-flex gap-2">
              <i class="bi bi-arrow-repeat flex-none mt-1 text-primary" aria-hidden="true"></i
              ><span>{{ how.failing }}</span>
            </li>
            <li v-if="how.fee" class="d-flex gap-2" data-test="how-fee">
              <i class="bi bi-credit-card flex-none mt-1 text-primary" aria-hidden="true"></i
              ><span
                >{{ how.fee.said
                }}<template v-if="how.fee.bank"
                  >{{ " " + t("portalSubscriptions.how.noBankFee")
                  }}<template v-if="session.can('methods') && business.portal.save_methods"
                    >{{ " "
                    }}<RouterLink :to="{ name: 'portal-methods', query: { add: 'bank' } }">{{
                      t("portalSubscriptions.how.addBank")
                    }}</RouterLink></template
                  ></template
                ></span
              >
            </li>
            <li class="d-flex gap-2">
              <i class="bi bi-toggle-off flex-none mt-1 text-primary" aria-hidden="true"></i
              ><span>{{ t("portalSubscriptions.how.off") }}</span>
            </li>
          </ul>
        </div>
      </div>
    </div>
    <div v-else class="card">
      <div class="card-body">
        <EmptyState :title="t('portalSubscriptions.none')" :level="2">
          {{
            business.facts?.name
              ? t("portalSubscriptions.noneBody", { business: business.facts.name })
              : t("portalSubscriptions.noneBodyNoName")
          }}
        </EmptyState>
      </div>
    </div>
  </template>
</template>
