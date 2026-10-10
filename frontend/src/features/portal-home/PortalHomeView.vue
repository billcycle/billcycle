<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, type RouteLocationRaw } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import StepsChart from "@/components/StepsChart.vue";
import { useLoad } from "@/composables/useLoad";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { getAccount } from "@/features/portal-account/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getPayments, receiptPDF, type TheirPayment } from "@/features/portal-payments/api";
import WaitingQuotes from "@/features/portal-home/components/WaitingQuotes.vue";
import { getPeople } from "@/features/portal-people/api";
import { getQuotes } from "@/features/portal-quotes/api";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore, type Switch } from "@/stores/business";
import { usePortalAccountStore, type Billing } from "@/stores/portalAccount";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay, dayAndYear, longDay } from "@/utils/dates";

// The customer's front page in the portal (the drawings' portal-home, layout B, where what they owe is in the account
// card beside it): their balance over the last twelve months, as the mark draws it, and the invoices to pay, the
// soonest due first, each opening the invoice, with All invoices; then side by side, their subscription and their last
// three payments, each with what they paid in all, the day and how ("autopay" for one autopay made, as drawn), and its
// receipt, with All payments. A customer who has not been sent an invoice yet is welcomed instead, with whose billing
// this is, and told that their invoices will show here.
//
// The Subscription card is the drawing's: the subscription's name, what each invoice bills before tax and how often,
// with the day of its next invoice ("$950.00 every month · next Jan 1, 2027"), or of its first before it starts, or the
// day it ends once the customer cancelled it, and where it stands, with Manage, which opens its page. A customer with
// several has them listed in one card, each name opening its page, and Manage opening the subscriptions (not drawn);
// those that ended are left out, and with none left, so is the card. It is read from what the frame was told for the
// account card, so says nothing until that is answered, or when it could not be.
//
// The frame asks where the customer stands, for the card; this page shows the rest of the same answer, and, if the
// server could not give it, says so with a way to ask again. The payments are the Payments page's list, read for the
// card; one that cannot be read leaves the card out, as the overview is about what is owed, and Payments says why.
//
// Each invoice that can be paid online has Pay beside it, which opens the Pay page with only that invoice ticked. While
// Settings › Customer portal has paying turned off, nothing is, and To pay says whom to write to instead.
//
// Waiting for you, over To pay, lists the quotes waiting for the customer's answer, as Quotes has them, each by what it
// is for, its number, what it comes to once and every month, and the last day it is valid, with Review, which opens
// it. It is left out while none waits, or when they could not be read, as Quotes says why; a customer not yet invoiced
// has it over the welcome (not drawn), as a quote is often what comes first.
//
// A customer not yet invoiced whose subscription's first invoice is coming has the drawing's portal-home:new: when it
// comes, and what it bills, with the setup from the quote they approved; the steps that make it easy, each with the way
// to it, or Done: a payment method saved, a PayPal account named among them while one can be saved; autopay on for the
// subscription, whose Turn on opens Turning autopay on; their company details' name and address filled in, as Company
// details keeps them; and anybody else among their people, as People lists them, whose Add opens it. A step whose page
// Settings › Customer portal has turned off is left out, as nothing there could take it. Beside the
// invoices, the Quotes card names the quotes that made their subscriptions, who approved each and when, each opening its
// page.
//
// Each part is for a person whose role at the customer sees it (services/portal/roles.go), and is asked for only then:
// Waiting for you for one who answers quotes, the payments for one who sees them, and the steps that make a new
// customer's first invoice easy, every one of which is the account owners' to take, for an owner. The Quotes card beside
// a new customer's invoices opens quotes, so is for one who answers them too.
//
// A person who pays the customer's invoices (the role Pays invoices), as a bookkeeper does, has the drawing's
// portal-home:bookkeeper instead: for whom they pay, and their firm, under the greeting ("Paying for Harbor & Pine
// Dental · Cole Bookkeeping"); with two customers or more, that this one sign-in pays for them all, each seeing only its
// own account, and that the account card switches between them; then what is to pay, with Pay all for whatever can be
// paid online, and the last payments under it, the width of the page. The balance chart and the Subscription card are
// the account's own business, so are left out, as drawn. With nothing to pay online, To pay offers All invoices, as an
// owner's does. Staff viewing the portal as such a person see the one customer viewed, so are not told of the others.
const session = usePortalSessionStore();
const account = usePortalAccountStore();
const business = useBusinessStore();
const { t } = useI18n();

const words = usePaymentWords();
const subWords = useSubscriptionWords();

// paying is whether the person pays the customer's invoices, as a bookkeeper does, whose overview is drawn apart.
const paying = computed(() => session.me?.role === "pays");

const payments = useLoad(() => getPayments());
onMounted(() => {
  if (session.can("payments")) {
    void payments.load();
  }
});

const waitingCount = usePortalQuotesStore();
const quotes = useLoad(async () => {
  const p = await getQuotes();
  waitingCount.count = p.waiting.length;
  return p;
});
onMounted(() => {
  if (session.can("quotes")) {
    void quotes.load();
  }
});
const waiting = computed(() => quotes.data.value?.waiting ?? []);
const recent = computed(() => (payments.data.value?.payments ?? []).slice(0, 3));
// How a payment came, under its amount: by autopay, as the drawing says it, or its way.
const how = (p: TheirPayment): string => (p.autopay ? t("portalHome.byAutopay") : words.how(p));

type Sub = Billing["subscriptions"][number];
// The subscriptions the Subscription card shows: all but those that ended, and none to a person who pays the invoices.
const subs = computed(() =>
  paying.value ? [] : (account.billing?.subscriptions ?? []).filter((s) => s.status !== "ended"),
);
const tab = (s: Sub) => standing({ status: s.status, cancelled: s.cancelled ?? null });
// subLine is a subscription's line under its name: what each invoice bills and how often, without the day of the month,
// as the drawing has it, and the day of its next invoice (its first before it starts) or the day it ends once
// cancelled, written with its year when that is not the business's year.
function subLine(s: Sub): string {
  const said = {
    amount: subWords.amount(s.amount, s.currency),
    every: subWords.everyAfter({ every_count: s.every_count, every_unit: s.every_unit, on_day: 0 }),
  };
  const year = new Date(Number(account.billing!.today.slice(0, 4)), 0, 1);
  if (s.cancelled) {
    return t("portalHome.subEnds", { ...said, day: calendarDay(s.cancelled.ends_on, year) });
  }
  if (s.next) {
    const day = calendarDay(s.next.on, year);
    return s.status === "scheduled"
      ? t("portalHome.subFirst", { ...said, day })
      : t("portalHome.subNext", { ...said, day });
  }
  return t("portalHome.subAlone", said);
}

// ---- a new customer's first invoice, and the steps that make it easy
const coming = computed(() =>
  account.overview?.invoiced === false && session.can("methods") && session.can("account") ? account.coming : null,
);
// Their company details and their people are read for the steps alone, once the card shows.
const details = useLoad(() => getAccount());
const people = useLoad(async () => (await getPeople()).items);
watch(
  () => coming.value !== null,
  (shown) => {
    if (shown && !details.data.value) {
      void details.load();
    }
    if (shown && !people.data.value) {
      void people.load();
    }
  },
  { immediate: true },
);
const thisYear = (): Date => new Date(Number((account.billing?.today ?? "").slice(0, 4)), 0, 1);
type Coming = NonNullable<typeof coming.value>;
// each is what each invoice bills before tax, for how long: "$79.00 a month".
const each = (s: Coming): string => subWords.amountPer(s.amount, s.currency, { ...s, on_day: 0 });
const firstBills = computed(() => {
  const s = coming.value!;
  const once = (s.next!.lines ?? []).filter((l) => l.once);
  if (once.length === 0) {
    return t("portalHome.firstBills", { name: s.name, each: each(s) });
  }
  const said = {
    name: s.name,
    each: each(s),
    setup: subWords.amount(
      once.reduce((n, l) => n + l.amount, 0),
      s.currency,
    ),
  };
  return s.quote?.approved_on
    ? t("portalHome.firstBillsQuote", { ...said, day: calendarDay(s.quote.approved_on, thisYear()) })
    : t("portalHome.firstBillsSetup", said);
});
interface Step {
  key: string;
  icon: string;
  title: string;
  sub: string;
  done: boolean;
  to: RouteLocationRaw;
  go: string;
}
const steps = computed((): Step[] => {
  const s = coming.value!;
  const d = details.data.value;
  return [
    {
      key: "method",
      icon: "credit-card",
      title: t("portalHome.methodStep"),
      sub: account.autopay?.kinds?.includes("paypal")
        ? t("portalHome.methodStepSubPayPal")
        : t("portalHome.methodStepSub"),
      done: (account.autopay?.methods ?? []).length > 0,
      to: { name: "portal-methods", query: { add: "card" } },
      go: t("portalHome.methodStepGo"),
    },
    {
      key: "autopay",
      icon: "arrow-repeat",
      title: t("portalHome.autopayStep"),
      sub: t("portalHome.autopayStepSub", { name: s.name, each: each(s), day: longDay(s.next!.on) }),
      done: account.autopay?.status === "on" && s.charge_itself,
      to: { name: "portal-subscription", params: { id: s.id }, query: { autopay: "on" } },
      go: t("portalHome.autopayStepGo"),
    },
    {
      key: "details",
      icon: "building",
      title: t("portalHome.detailsStep"),
      sub: t("portalHome.detailsStepSub"),
      done: !!d && d.address_line1.trim() !== "" && d.city.trim() !== "",
      to: { name: "portal-account" },
      go: t("portalHome.detailsStepGo"),
    },
    {
      key: "people",
      icon: "people",
      title: t("portalHome.peopleStep"),
      sub: t("portalHome.peopleStepSub"),
      done: (people.data.value ?? []).length > 1,
      to: { name: "portal-people" },
      go: t("portalHome.peopleStepGo"),
    },
  ].filter((step) => business.portal[stepSwitch[step.key]!]);
});
// stepSwitch is the switch of Settings › Customer portal each step's page needs.
const stepSwitch: Record<string, Switch> = {
  method: "save_methods",
  autopay: "autopay",
  details: "company_details",
  people: "people",
};
// stepsSaid is how many things make it easy, as the card says it over them: "Four things make it easy:", by how many
// there are, one to four.
const STEPS_SAID = ["portalHome.stepsOne", "portalHome.stepsTwo", "portalHome.stepsThree", "portalHome.steps"];
const stepsSaid = computed(() => t(STEPS_SAID[steps.value.length - 1] ?? "portalHome.steps"));
const done = computed(() => steps.value.filter((s) => s.done).length);
const progress = computed(() => Math.round((done.value / Math.max(steps.value.length, 1)) * 100));
// payOff is whether To pay says whom to write to, as Settings › Customer portal has paying turned off: for a person
// whose role pays, while something is owed.
const payOff = computed(() => !business.portal.pay && session.can("pay") && (overview.value?.open.length ?? 0) > 0);
// The quotes that made their subscriptions, each once, to a person who sees quotes.
const madeBy = computed(() => {
  if (!session.can("quotes")) {
    return [];
  }
  const out = new Map<string, NonNullable<Coming["quote"]>>();
  for (const s of account.billing?.subscriptions ?? []) {
    if (s.quote && !out.has(s.quote.number)) {
      out.set(s.quote.number, s.quote);
    }
  }
  return [...out.values()];
});

const first = computed(() => session.me?.person.first_name ?? "");
const customer = computed(() => session.me?.customer.name ?? "");
const overview = computed(() => account.overview);

const greeting = computed(() => {
  const welcome = overview.value?.invoiced === false;
  if (first.value) {
    return t(welcome ? "portalHome.welcome" : "portalHome.hello", { name: first.value });
  }
  return t(welcome ? "portalHome.welcomeNoName" : "portalHome.helloNoName");
});

const sub = computed(() => {
  const name = business.facts?.name ?? "";
  if (paying.value) {
    const firm = session.me?.person.firm ?? "";
    return firm
      ? t("portalHome.payingForFirm", { customer: customer.value, firm })
      : t("portalHome.payingFor", { customer: customer.value });
  }
  return overview.value?.invoiced === false && name
    ? t("portalHome.billsYou", { customer: customer.value, business: name })
    : customer.value;
});

// The line under it, to a person who pays for several customers with one sign-in, and can switch between them.
const oneSignIn = computed(() => {
  const n = session.me?.accounts ?? 0;
  if (!paying.value || n < 2 || session.me?.viewing) {
    return "";
  }
  const name = business.facts?.name ?? "";
  return name ? t("portalHome.oneSignIn", { n, business: name }) : t("portalHome.oneSignInNoName", { n });
});

// Pay all, for whatever can be paid online, as the bookkeeper's To pay offers it: "Pay all, $4,294.80".
const payAll = computed(() => {
  const o = account.offer;
  return paying.value && account.payable && o
    ? t("portalHome.payAll", { amount: words.amount(o.owed, o.currency) })
    : "";
});

// What the chart's line says after how it moves: since when they are late, when the next is due, or that all is paid.
// Being late comes first, even with another invoice still to come, as it is what most needs doing.
const outlook = computed(() => {
  const o = overview.value!;
  if (o.open.length === 0) {
    return t("portalHome.allPaid");
  }
  return o.overdue_since
    ? t("portalHome.overdueSince", { day: longDay(o.overdue_since) })
    : t("portalHome.nextDue", { day: longDay(o.next_due) });
});
</script>

<template>
  <PageHead :title="greeting" :sub="sub" />
  <p v-if="oneSignIn" class="small text-body-secondary d-flex gap-2 mb-4" data-test="one-sign-in">
    <i class="bi bi-people flex-none mt-1" aria-hidden="true"></i><span>{{ oneSignIn }}</span>
  </p>
  <div v-if="account.problem && !overview" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ account.problem }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="account.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-else-if="overview?.invoiced">
    <div v-if="!paying" class="card mb-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalHome.chartTitle") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <StepsChart :history="overview.history" :currency="overview.currency" :label="t('portalHome.chartTitle')" />
        <p class="small text-body-secondary mb-0 mt-1">{{ t("portalHome.upAndDown") }} {{ outlook }}</p>
      </div>
    </div>
    <WaitingQuotes v-if="waiting.length > 0" :quotes="waiting" class="mb-4" />
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalHome.toPay") }}</h2>
        </div>
        <div class="bc-acts">
          <RouterLink v-if="payAll" :to="{ name: 'portal-pay' }" class="btn btn-sm btn-primary">{{
            payAll
          }}</RouterLink>
          <RouterLink v-else :to="{ name: 'portal-invoices' }" class="btn btn-sm btn-outline-secondary">{{
            t("portalHome.allInvoices")
          }}</RouterLink>
        </div>
      </div>
      <PortalInvoiceTable
        v-if="overview.open.length > 0"
        :invoices="overview.open"
        :today="overview.today"
        :payable="account.payableInvoice"
      />
      <p v-else class="text-body-secondary m-0 p-3">{{ t("portalHome.noneToPay") }}</p>
      <PortalTurnedOff v-if="payOff" what="pay" class="border-top p-3" />
    </div>
    <div v-if="subs.length > 0 || recent.length > 0" class="mt-4">
      <div class="row g-4">
        <div v-if="subs.length > 0" class="col-md-6">
          <div class="card" data-test="subscription">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ subs.length === 1 ? t("portalHome.subscription") : t("portalHome.subscriptions") }}</h2>
              </div>
              <div class="bc-acts">
                <RouterLink
                  :to="
                    subs.length === 1
                      ? { name: 'portal-subscription', params: { id: subs[0]!.id } }
                      : { name: 'portal-subscriptions' }
                  "
                  class="btn btn-sm btn-outline-secondary"
                  >{{ t("portalHome.manage") }}</RouterLink
                >
              </div>
            </div>
            <div v-if="subs.length === 1" class="card-body">
              <div class="d-flex align-items-start gap-3">
                <span class="bc-org" aria-hidden="true"><i class="bi bi-arrow-repeat"></i></span>
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold">{{ subs[0]!.name }}</div>
                  <div class="small text-body-secondary">{{ subLine(subs[0]!) }}</div>
                </div>
                <StatusBadge :tone="subWords.tone(tab(subs[0]!))">{{ subWords.status(tab(subs[0]!)) }}</StatusBadge>
              </div>
            </div>
            <ul v-else class="list-group list-group-flush">
              <li v-for="s in subs" :key="s.id" class="list-group-item d-flex align-items-start gap-3">
                <span class="bc-org" aria-hidden="true"><i class="bi bi-arrow-repeat"></i></span>
                <div class="flex-grow-1 min-w-0">
                  <RouterLink
                    :to="{ name: 'portal-subscription', params: { id: s.id } }"
                    class="fw-semibold link-body-emphasis text-decoration-none"
                    >{{ s.name }}</RouterLink
                  >
                  <div class="small text-body-secondary">{{ subLine(s) }}</div>
                </div>
                <StatusBadge :tone="subWords.tone(tab(s))">{{ subWords.status(tab(s)) }}</StatusBadge>
              </li>
            </ul>
          </div>
        </div>
        <div v-if="recent.length > 0" :class="paying ? 'col-12' : 'col-md-6'" data-test="recent-payments">
          <div class="card">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ t("portalHome.recentPayments") }}</h2>
              </div>
              <div class="bc-acts">
                <RouterLink :to="{ name: 'portal-payments' }" class="btn btn-sm btn-outline-secondary">{{
                  t("portalHome.allPayments")
                }}</RouterLink>
              </div>
            </div>
            <ul class="list-group list-group-flush">
              <li v-for="p in recent" :key="p.number" class="list-group-item d-flex align-items-center gap-3">
                <BrandMark :way="p" />
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold bc-money">{{ words.amount(p.amount + p.fee, p.currency) }}</div>
                  <div class="small text-body-secondary">
                    {{
                      t("portalHome.paidHow", {
                        day: dayAndYear(p.received_on),
                        how: how(p),
                      })
                    }}
                  </div>
                </div>
                <a :href="receiptPDF(p.number)" class="small text-nowrap"
                  >{{ t("portalHome.receipt") }}<span class="visually-hidden">{{ " " + p.receipt }}</span></a
                >
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </template>
  <template v-else-if="overview">
    <div v-if="coming" class="card mb-4" data-test="first-invoice">
      <div class="card-body">
        <div class="row g-4">
          <div class="col-lg-5">
            <h2 class="h5">{{ t("portalHome.firstComes", { day: longDay(coming.next!.on) }) }}</h2>
            <p class="text-body-secondary">
              {{ steps.length > 0 ? `${firstBills} ${stepsSaid}` : firstBills }}
            </p>
            <div
              v-if="steps.length > 0"
              class="progress"
              role="progressbar"
              :aria-label="t('portalHome.gettingSet')"
              :aria-valuenow="progress"
              aria-valuemin="0"
              aria-valuemax="100"
              style="height: 8px"
            >
              <div class="progress-bar" :style="{ width: `${progress}%` }"></div>
            </div>
            <p v-if="steps.length > 0" class="small text-body-secondary mt-2 mb-0">
              {{ t("portalHome.stepsDone", { done, n: steps.length }) }}
            </p>
          </div>
          <div v-if="steps.length > 0" class="col-lg-7">
            <ul class="list-group">
              <li
                v-for="step in steps"
                :key="step.key"
                class="list-group-item d-flex align-items-center gap-3"
                :data-test="`step-${step.key}`"
              >
                <i
                  :class="[
                    'bi flex-none',
                    step.done ? 'bi-check-circle-fill text-success' : `bi-${step.icon} text-body-secondary`,
                  ]"
                  aria-hidden="true"
                ></i>
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold">{{ step.title }}</div>
                  <div class="small text-body-secondary">{{ step.sub }}</div>
                </div>
                <span v-if="step.done" class="small text-success fw-semibold">{{ t("portalHome.stepDone") }}</span>
                <RouterLink v-else :to="step.to" class="btn btn-outline-secondary btn-sm">{{ step.go }}</RouterLink>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>
    <WaitingQuotes v-if="waiting.length > 0" :quotes="waiting" class="mb-4" />
    <div class="row g-4">
      <div :class="madeBy.length > 0 ? 'col-lg-6' : 'col-12'">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("portal.invoices") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <EmptyState :title="t('portal.noInvoices')" :level="3">
              {{
                business.facts?.name
                  ? t("portal.noInvoicesBody", { business: business.facts.name })
                  : t("portal.noInvoicesBodyNoName")
              }}
            </EmptyState>
          </div>
        </div>
      </div>
      <div v-if="madeBy.length > 0" class="col-lg-6">
        <div class="card" data-test="quotes">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("portalHome.quotes") }}</h2>
            </div>
          </div>
          <div class="card-body vstack gap-3">
            <div v-for="q in madeBy" :key="q.number" class="d-flex align-items-start gap-3">
              <span class="bc-org" aria-hidden="true"><i class="bi bi-check2"></i></span>
              <div class="min-w-0">
                <RouterLink
                  :to="{ name: 'portal-quote', params: { number: q.number } }"
                  class="fw-semibold link-body-emphasis text-decoration-none"
                  >{{ q.title }}</RouterLink
                >
                <div class="small text-body-secondary">
                  {{
                    q.approved_on
                      ? t("portalHome.quoteApproved", {
                          number: q.number,
                          day: calendarDay(q.approved_on, thisYear()),
                          name: q.approved_by,
                        })
                      : q.number
                  }}
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
