// SPDX-License-Identifier: Apache-2.0
// Where the signed-in customer stands: what they owe, the invoices that make it up and their balance over the year. The
// portal's frame shows it in the account card beside every page, and the overview shows the rest, so it is asked for
// here, once, by the frame, rather than by each page; a page that changes what is owed asks again. It is asked for here
// rather than through a feature's own calls because the frame, which shows it, sits below the features.
//
// With it comes what the customer can pay online (the Pay page's own answer, api/v1/portal/pay), which says whether
// the Pay buttons beside what is owed are offered at all, and what each way to pay comes to.
//
// The card also says whether autopay is on, and what it charges next, from autopay and the subscriptions, as their own
// pages have them (api/v1/portal/autopay and api/v1/portal/subscriptions), which the overview's Subscription card and
// the Payments page's By autopay read too. They are asked for apart (loadAutopay), by the frame as it opens and by a
// page that changes autopay, as nothing else changes them.
//
// Each part is asked only of a person whose role at the customer sees it (services/portal/roles.go): what can be paid
// online of one who pays, and autopay and the subscriptions of one who sees them. The server refuses the rest, so the
// card leaves out what was not asked, as it does what could not be told. Until somebody is known, everything is asked,
// and the server answers for itself.

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, ref } from "vue";

import { call, errorMessage } from "@/api/http";
import { usePortalSessionStore, type Capability } from "@/stores/portalSession";

// Owed is what open invoices come to in one currency, in its minor units (api/v1/portal/overview, owedResponse).
export interface Owed {
  currency: string;
  total: number;
}

// OpenInvoice is an invoice still to pay, as the overview lists it under To pay (openResponse): what it came to, what
// is left to pay of it once payments have paid some, and what of that bank payments still clearing bring.
export interface OpenInvoice {
  number: string;
  title: string;
  issued_on: string;
  due_on: string;
  currency: string;
  total: number;
  balance: number;
  clearing: number;
}

// BalanceStep is the balance after a move on a day (stepResponse).
export interface BalanceStep {
  on: string;
  balance: number;
}

// BalanceHistory is the balance over the last year, in the customer's own currency: what it was as the year began, and
// after each move since, what rose first on a day (historyResponse).
export interface BalanceHistory {
  from: string;
  to: string;
  opening: number;
  steps: BalanceStep[];
}

// PortalOverview is where the customer stands (overviewResponse). today is the business's day, which says what is late
// and how long until the next is due. owed is empty when nothing is owed, the customer's own currency first otherwise.
// open is the soonest due first. next_due and overdue_since are "" when there is none. invoiced is whether they have
// been sent an invoice, which a customer new to the portal has not.
export interface PortalOverview {
  today: string;
  currency: string;
  owed: Owed[];
  open: OpenInvoice[];
  next_due: string;
  overdue_since: string;
  overdue: number;
  invoiced: boolean;
  history: BalanceHistory;
}

// PayOffer is what the customer can pay online, as much of the Pay page's answer (api/v1/portal/pay, payResponse) as
// the pages beside it use: whether the card provider takes payments now; the customer's currency, and the open invoices
// that can be paid online in it, by number with what is still owed of each, the ways it takes of those offered, and
// whether a part of it may be paid; the ways offered ("card", "paypal", "bank_account"), PayPal among them only while
// PayPal takes payments, whatever ready says; what a card costs more, and what PayPal does, each a percent and a fixed
// amount in minor units, both 0 for nothing; and the least part that may be paid, 0 while part payments are off.
export interface PayOffer {
  ready: boolean;
  currency: string;
  invoices: { number: string; owed: number; methods: string[]; parts: boolean }[];
  methods: string[];
  card_fee: { percent: number; fixed: number };
  paypal_fee: { percent: number; fixed: number };
  least: number;
}

// AutopayGlance is as much of autopay (autopayResponse) as the account card says: whether it is on, off or waiting for a
// method ("paused"); the card, bank account or PayPal account it charges; the day it charges each invoice, "issued" or
// "due"; and what a card costs more, a percent and a fixed amount in minor units, and a PayPal account. The overview's
// steps for a new customer ask whether any method is saved, and the card waiting for a method names the kinds it may
// charge, but not once autopay is kept from the one it charged (left_out).
export interface AutopayGlance {
  status: string;
  methods?: { id: number }[];
  kinds?: string[];
  left_out?: string;
  method: { method: string; brand: string; bank: string; last4: string } | null;
  charge_on: string;
  card_fee: { percent: number; fixed: number };
  paypal_fee: { percent: number; fixed: number };
}

// Billing is as much of the customer's subscriptions (subscriptionsResponse) as the account card and the overview say:
// each one, what it is called, where it stands, whether autopay pays it, what each invoice bills before tax and how
// often, and its next invoice, null when none is coming, with what each line of it comes to and whether it is billed
// once, with the day it runs to once the customer cancelled it, the charge autopay is still to make for an invoice it
// sent, and the quote whose approval made it; and the business's day.
export interface Billing {
  subscriptions: {
    id: number;
    name: string;
    status: "scheduled" | "active" | "paused" | "ended";
    charge_itself: boolean;
    currency: string;
    amount: number;
    every_count: number;
    every_unit: "days" | "weeks" | "months" | "years";
    next: { on: string; due_on: string; total: number; lines?: { amount: number; once: boolean }[] } | null;
    cancelled?: { ends_on: string } | null;
    pending?: { amount: number; on: string } | null;
    quote?: { number: string; title: string; approved_by: string; approved_on: string } | null;
  }[];
  today: string;
}

export const usePortalAccountStore = defineStore("portalAccount", () => {
  const session = usePortalSessionStore();
  const may = (c: Capability): boolean => !session.me || session.can(c);

  // What the server last said, and null until it has said.
  const overview = ref<PortalOverview | null>(null);
  // problem is why the last question went unanswered, for the overview to say, and "" when it was answered.
  const problem = ref("");
  // What the customer can pay online, and null until the server has said, or when it could not: the pages then offer
  // no Pay, as what is owed is still shown, and the Pay page says why when opened.
  const offer = ref<PayOffer | null>(null);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;
  // Autopay and the subscriptions it pays, null until the server has said, or when it could not: the card then says
  // nothing of autopay. glancing numbers their questions as asking does.
  const autopay = ref<AutopayGlance | null>(null);
  const billing = ref<Billing | null>(null);
  let glancing = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    const standing = call<PortalOverview>("GET", "/portal/overview");
    const offered = may("pay") ? call<PayOffer>("GET", "/portal/pay").catch(() => null) : Promise.resolve(null);
    try {
      const answer = await standing;
      if (n === asking) {
        overview.value = answer;
        problem.value = "";
      }
    } catch (e) {
      if (n === asking) {
        problem.value = errorMessage(e);
      }
    }
    const pay = await offered;
    if (n === asking) {
      offer.value = pay;
    }
  }

  async function loadAutopay(): Promise<void> {
    const n = ++glancing;
    if (!may("subscriptions")) {
      autopay.value = null;
      billing.value = null;
      return;
    }
    const [a, b] = await Promise.all([
      call<AutopayGlance>("GET", "/portal/autopay").catch(() => null),
      call<Billing>("GET", "/portal/subscriptions").catch(() => null),
    ]);
    if (n === glancing) {
      autopay.value = a;
      billing.value = b;
    }
  }

  // ways are the ways the customer can pay online now, as the Pay page offers them: PayPal while PayPal takes payments,
  // which the server lists it only then, and a card or a bank account while the card provider does.
  const ways = computed(() => (offer.value?.methods ?? []).filter((m) => m === "paypal" || !!offer.value?.ready));

  // toPay are the open invoices that can be paid online now, each with the ways it can be: those of ways it takes, as
  // staff can turn ways off for one. A business that takes PayPal alone has them too.
  const toPay = computed(() =>
    (offer.value?.invoices ?? [])
      .map((i) => ({ ...i, methods: ways.value.filter((w) => i.methods.includes(w)) }))
      .filter((i) => i.methods.length > 0),
  );
  // payable is whether Pay is offered at all, and owed what Pay all pays: what those invoices come to.
  const payable = computed(() => toPay.value.length > 0);
  const owed = computed(() => toPay.value.reduce((sum, i) => sum + i.owed, 0));

  // payableInvoice is whether the open invoice numbered number can be paid online now; waysFor the ways it can be, none
  // when it cannot; and leastFor the least part of it that may be paid, 0 when it is paid in full.
  const find = (number: string) => toPay.value.find((i) => i.number === number);
  const payableInvoice = (number: string): boolean => !!find(number);
  const waysFor = (number: string): string[] => find(number)?.methods ?? [];
  const leastFor = (number: string): number => (find(number)?.parts ? offer.value!.least : 0);

  // coming is the subscription whose next invoice comes first, of those not cancelled, and null for none: for a customer
  // not invoiced yet, the one their first invoice comes from, which the overview and the invoices page say.
  const coming = computed(() => {
    const subs = (billing.value?.subscriptions ?? []).filter((s) => s.next && !s.cancelled);
    return subs.reduce<(typeof subs)[number] | null>((a, s) => (!a || s.next!.on < a.next!.on ? s : a), null);
  });

  // forget drops what was said, when whoever it was said to signs out, so that nobody signing in after them in this
  // browser sees it, even for a moment.
  function forget(): void {
    asking++;
    glancing++;
    overview.value = null;
    problem.value = "";
    offer.value = null;
    autopay.value = null;
    billing.value = null;
  }

  return {
    overview,
    problem,
    offer,
    autopay,
    billing,
    ways,
    toPay,
    payable,
    owed,
    payableInvoice,
    waysFor,
    leastFor,
    coming,
    load,
    loadAutopay,
    forget,
  };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(usePortalAccountStore, import.meta.hot));
}
