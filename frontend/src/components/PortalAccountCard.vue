<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, type RouteLocationRaw } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StepsChart from "@/components/StepsChart.vue";
import type { AutopayGlance, Billing, PortalOverview } from "@/stores/portalAccount";
import type { PortalCustomer } from "@/stores/portalSession";
import { calendarDay, monthAndYear } from "@/utils/dates";
import { cardFee, feeTerms } from "@/utils/fees";
import { bankName, cardName, payPalName } from "@/utils/methodNames";
import { money } from "@/utils/money";

// The account card at the top of the portal's side (the drawings' layout B): the customer, since when the business has
// billed them, or for somebody who signs in for several customers the switcher between them in its place (the head
// slot), and the one large figure in the portal, what they owe, with how many invoices that is and when the next
// falls due; and under it their balance over the last year, drawn small, once they have been sent an invoice.
//
// The drawing's card says "next due" even of a day gone by; when any invoice is late, this says how many and since when
// instead, as the drawing's own correction for its other customers does (portalAs). What is owed in a currency other
// than the customer's own, which happens only when a customer who chooses theirs has changed it, follows the figure on
// a line of its own, as nothing is converted. Once something owed can be paid online (payable), Pay now opens the Pay
// page with every open invoice ticked.
//
// Under a rule, autopay, as the drawing's card has it: on, with the card, bank account or PayPal account it charges,
// and the next charge, what the soonest invoice of a subscription that bills comes to with the card fee, or PayPal's,
// and the day autopay charges it; or off, with Turn it on, which leads to the subscription, or to Subscriptions when
// there are several. Waiting for a method (not drawn), it says so, with the way to choose one, a PayPal account among
// them while autopay may charge one. Both ways are for a person whose role manages autopay (manage); anybody else is
// told only where autopay stands, as the account's owners decide it. A customer with no subscription to pay hears
// nothing of autopay while it is off. Once every subscription autopay would charge is cancelled, the next charge gives
// way to no more, by the day the last ends, as drawn.
//
// An invoice a subscription sent that autopay is still to charge, waiting for its day or to be tried again, is a
// charge to come as much as the next run's, and the sooner of the two is the next charge: so a cancelled or ended one's
// last invoice, which stays owed and is paid as usual, is said in place of no more charges until it is paid.
const props = withDefaults(
  defineProps<{
    customer: PortalCustomer;
    overview: PortalOverview | null;
    payable?: boolean;
    autopay?: AutopayGlance | null;
    billing?: Billing | null;
    manage?: boolean;
  }>(),
  { autopay: null, billing: null, manage: true },
);
const { t, locale } = useI18n();

const figure = computed(() => {
  const o = props.overview!;
  const own = o.owed[0];
  return own ? money(own.total, own.currency, locale.value) : money(0, o.currency, locale.value);
});

const others = computed(() =>
  new Intl.ListFormat(locale.value, { type: "conjunction" }).format(
    props.overview!.owed.slice(1).map((o) => money(o.total, o.currency, locale.value)),
  ),
);

// glance is what the card says of autopay, or null when it says nothing.
type Glance =
  | { on: true; title: string; line: string }
  | { on: false; paused: boolean; to: RouteLocationRaw; n: number; paypal: boolean };
const glance = computed<Glance | null>(() => {
  const a = props.autopay;
  const b = props.billing;
  if (!a || !b) {
    return null;
  }
  const m = a.method;
  if (a.status === "on" && m) {
    const name =
      m.method === "paypal"
        ? payPalName()
        : m.method === "bank_account"
          ? bankName(m.bank, m.last4)
          : cardName(m.brand, m.last4);
    // The fee follows what autopay charges: a card's, PayPal's, or none for a bank account.
    const terms = m.method === "paypal" ? a.paypal_fee : m.method === "card" ? a.card_fee : { percent: 0, fixed: 0 };
    const due = a.charge_on === "due";
    const charged = b.subscriptions.filter((x) => x.charge_itself);
    const next = [
      ...charged
        .filter((x) => (x.status === "active" || x.status === "scheduled") && x.next)
        .map((x) => ({ currency: x.currency, total: x.next!.total, day: due ? x.next!.due_on : x.next!.on })),
      ...charged
        .filter((x) => x.pending)
        .map((x) => ({ currency: x.currency, total: x.pending!.amount, day: x.pending!.on })),
    ].sort((p, q) => (p.day < q.day ? -1 : p.day > q.day ? 1 : 0))[0];
    let line = "";
    if (next) {
      const fee = cardFee(terms.percent, terms.fixed, next.total);
      const said = {
        amount: money(next.total + fee, next.currency, locale.value),
        day: calendarDay(next.day, new Date(Number(b.today.slice(0, 4)), 0, 1)),
        fee: feeTerms(terms.percent, terms.fixed, next.currency, locale.value),
      };
      if (fee <= 0) {
        line = t("portal.nextCharge", said);
      } else {
        line = m.method === "paypal" ? t("portal.nextChargePayPalFee", said) : t("portal.nextChargeFee", said);
      }
    } else {
      const ending = b.subscriptions
        .filter((x) => x.charge_itself && x.status !== "ended" && x.cancelled)
        .map((x) => x.cancelled!.ends_on)
        .sort();
      if (ending.length > 0) {
        const day = calendarDay(ending.at(-1)!, new Date(Number(b.today.slice(0, 4)), 0, 1));
        line = t("portal.noMoreCharges", { day }, ending.length);
      }
    }
    return { on: true, title: t("portal.autopayOn", { method: name }), line };
  }
  const live = b.subscriptions.filter((x) => x.status !== "ended" && !x.cancelled);
  if (live.length === 0) {
    return null;
  }
  const to: RouteLocationRaw =
    live.length === 1 ? { name: "portal-subscription", params: { id: live[0]!.id } } : { name: "portal-subscriptions" };
  return { on: false, paused: a.status === "paused", to, n: live.length, paypal: !!a.kinds?.includes("paypal") };
});

const standing = computed(() => {
  const o = props.overview!;
  if (o.open.length === 0) {
    return t("portal.nothingToPay");
  }
  const invoices = t("portal.openCount", o.open.length);
  return o.overdue > 0
    ? t("portal.overdueSince", { invoices, n: o.overdue, day: calendarDay(o.overdue_since) })
    : t("portal.nextDue", { invoices, day: calendarDay(o.next_due) });
});
</script>

<template>
  <div class="card bc-acard">
    <div class="card-body">
      <slot name="head">
        <div class="d-flex align-items-center gap-2 mb-3">
          <OrgTile :name="customer.name" />
          <div class="min-w-0">
            <div class="fw-semibold text-truncate">{{ customer.name }}</div>
            <div class="small text-body-secondary">
              {{ t("portal.accountSince", { month: monthAndYear(customer.since) }) }}
            </div>
          </div>
        </div>
      </slot>
      <div class="bc-label">{{ t("portal.balanceDue") }}</div>
      <template v-if="overview">
        <div class="bc-figure">{{ figure }}</div>
        <div v-if="overview.owed.length > 1" class="small fw-semibold mt-1">
          {{ t("portal.alsoOwed", { amounts: others }) }}
        </div>
        <div class="small text-body-secondary mt-1">{{ standing }}</div>
        <div v-if="overview.invoiced" class="bc-acard-wave">
          <StepsChart
            :history="overview.history"
            :currency="overview.currency"
            :label="t('portal.balanceYear')"
            :height="34"
            bare
          />
        </div>
        <RouterLink v-if="payable" :to="{ name: 'portal-pay' }" class="btn btn-primary w-100 mt-2">{{
          t("portal.payNow")
        }}</RouterLink>
      </template>
      <!-- Until the server has said, the figure keeps its room, so that the card does not grow when it comes. -->
      <div v-else class="bc-figure placeholder-glow" aria-hidden="true"><span class="placeholder col-7"></span></div>
      <div v-if="glance" data-test="account-autopay">
        <hr class="my-3" />
        <template v-if="glance.on">
          <div class="d-flex align-items-center gap-2 small fw-semibold">
            <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ glance.title }}
          </div>
          <div v-if="glance.line" class="small text-body-secondary mt-1">{{ glance.line }}</div>
        </template>
        <template v-else>
          <div class="d-flex align-items-center gap-2 small fw-semibold">
            <i
              class="bi"
              :class="
                glance.paused ? 'bi-exclamation-triangle-fill text-warning' : 'bi-dash-circle text-body-secondary'
              "
              aria-hidden="true"
            ></i
            >{{ glance.paused ? t("portal.autopayPaused") : t("portal.autopayOff") }}
          </div>
          <I18nT
            v-if="manage"
            :keypath="glance.paused ? 'portal.chooseToPay' : 'portal.turnOnToPay'"
            :plural="glance.n"
            tag="div"
            class="small text-body-secondary mt-1"
            scope="global"
          >
            <template #turnOn>
              <RouterLink :to="glance.to">{{ t("portal.turnItOn") }}</RouterLink>
            </template>
            <template #choose>
              <RouterLink :to="glance.to">{{
                glance.paypal ? t("portal.chooseOnePayPal") : t("portal.chooseOne")
              }}</RouterLink>
            </template>
          </I18nT>
        </template>
      </div>
    </div>
  </div>
</template>
