<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";

import { entryTone } from "@/features/activity/composables/useEntryWords";
import type { Entry } from "@/features/customers/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { APPROVE } from "@/features/payments/composables/useTriesWords";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { calendarDay, dayAndTime, wallTime } from "@/utils/dates";
import { money } from "@/utils/money";
import { startSentence } from "@/utils/words";

// What happened with a customer, newest first, as a line each with when under it: who did it, in bold for a member of
// staff or BillCycle itself and plainly for the customer, and what they did, with a dot coloured as every timeline of
// entries colours it (entryTone). A draft invoice is said by what it comes to, and a sent one by its number; each by
// what it is for when it says. A quote is said by its number, which it has from its first save. A number is kept
// whole on its line, as drawn. A send later is said by when it goes, as a day and a time where the business is; an
// invitation or a sign-in link by the address it went to; a payment by its number, what it came to and how it came, as
// Activity says it; a subscription by its name, and the day the action names; a credit note by its number.
defineProps<{ entries: Entry[] }>();
const { t, te, locale } = useI18n();
const projectWords = useProjectWords();
const payment = usePaymentWords();

const text = (value: unknown): string => (typeof value === "string" ? value : "");

// fields are the fields a change names, in the words' order of them: "name, address and terms"; for a change to one of
// their people, what of the person it changed: "role and emails".
function fields(e: Entry): string {
  const named = Array.isArray(e.details.fields) ? e.details.fields.filter((f) => typeof f === "string") : [];
  const area = e.action === "customers.person_changed" ? "people.fields" : "customers.fields";
  const words = named.map((f) => (te(`${area}.${f}`) ? t(`${area}.${f}`) : f));
  return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(words);
}

// does is what one of their people does there, as an entry about them recorded it: "pays invoices".
function does(e: Entry): string {
  const key = `people.does.${text(e.details.role)}`;
  return te(key) ? t(key) : "";
}

// total is what an invoice came to, in its currency, as the entry recorded it.
function total(e: Entry): string {
  const [amount, currency] = [e.details.total, text(e.details.currency)];
  return typeof amount === "number" && /^[A-Z]{3}$/.test(currency) ? money(amount, currency, locale.value) : "";
}

// amount is what a payment came to, in its currency, as the entry recorded it, or the amount it recorded as name: as
// "left", what was recorded lost of a dispute lost for more than was left of its payment.
function amount(e: Entry, name = "amount"): string {
  const [minor, currency] = [e.details[name], text(e.details.currency)];
  return typeof minor === "number" && /^[A-Z]{3}$/.test(currency) ? money(minor, currency, locale.value) : "";
}

// how is how a payment came, as a list names it: "Check 3134", the card one paid online was paid with, "Visa ••4242",
// or the bank a bank payment comes from, "Ledyard Bank ••3307".
const how = (e: Entry): string =>
  payment.how({
    method: text(e.details.method),
    reference: text(e.details.reference),
    card: text(e.details.card),
    bank: text(e.details.bank),
    last4: text(e.details.last4),
  });

// The detail that keeps the day an action on a subscription names, as Activity reads it.
const SUBSCRIPTION_DAYS: Record<string, string> = {
  "subscriptions.paused": "until",
  "subscriptions.skipped": "skipped",
  "subscriptions.end_set": "ends_on",
  "subscriptions.cancelled": "ends_on",
  "subscriptions.start_moved": "starts_on",
};

// day is the day an action on a subscription names, "Jan 1", as the entry recorded it; "" for any other action.
function day(e: Entry): string {
  const field = SUBSCRIPTION_DAYS[e.action];
  const kept = field ? text(e.details[field]) : "";
  return /^\d{4}-\d{2}-\d{2}$/.test(kept) ? calendarDay(kept) : "";
}

// number is the number an entry names: its own, or the invoice autopay paused the customer's autopay or a subscription
// over.
const number = (e: Entry): string => text(e.details.number) || text(e.details.invoice) || text(e.details.autopay);

// when is when a send later goes, as the entry recorded it: "Wed, Dec 9, 8:00 AM".
function when(e: Entry): string {
  const at = text(e.details.at);
  return /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(at) ? wallTime(at) : "";
}

// keypath is the words for the entry's action, or the words for one these words do not know yet. An invoice's are
// the ones that name what it is for when it has a title and they can; a payment staff charged to the customer's saved
// card or bank account, with their agreement, has words of its own, however it then went; so does one paid with PayPal
// that was disputed, which no card holder's bank did, and so does the money a dispute lost took back; and so does
// autopay's try PayPal declined, and asking for its account to be updated, or for another bank account, as the emails
// name them, or for an invoice whose payment the bank wanted approved to be paid from its link; so do autopay and a subscription paused after autopay's last try at an invoice was declined; and so does
// autopay turned on with a PayPal account, as drawn; and so does a draft made from a project's time, by its hours.
// Staff's look at the portal names whom they saw it as, once a look records it.
function keypath(e: Entry): string {
  if (e.action === "portal.viewed" && text(e.details.person)) {
    return "customers.entries.portal.viewedAs";
  }
  // A way in sent to one of their people other than the contact names them.
  if ((e.action === "portal.invited" || e.action === "portal.link_sent") && text(e.details.person)) {
    return `customers.entries.${e.action}Person`;
  }
  if ((e.action === "payments.paid_online" || e.action === "payments.bank_started") && e.details.charged === true) {
    return "customers.entries.payments.charged";
  }
  if (e.action === "payments.disputed" && e.details.method === "paypal") {
    return "customers.entries.payments.disputedPayPal";
  }
  if (e.action === "payments.refunded" && e.details.reason === "dispute_lost") {
    return "customers.entries.payments.refundedDisputeLost";
  }
  if (e.action === "payments.autopay_declined" && e.details.method === "paypal") {
    return "customers.entries.payments.autopay_declinedPayPal";
  }
  if (e.action === "payments.autopay_asked" && e.details.code === APPROVE) {
    return "customers.entries.payments.autopay_askedToPay";
  }
  if (e.action === "payments.autopay_asked" && e.details.method === "paypal") {
    return "customers.entries.payments.autopay_askedPayPal";
  }
  if (e.action === "payments.autopay_asked" && e.details.method === "bank_account") {
    return "customers.entries.payments.autopay_askedBank";
  }
  if (e.action === "payments.autopay_paused" && e.details.declined === true) {
    return "customers.entries.payments.autopay_paused_declined";
  }
  if (e.action === "subscriptions.paused" && text(e.details.autopay)) {
    return "customers.entries.subscriptions.pausedByAutopay";
  }
  if (e.action === "payments.autopay_on" && e.details.method === "paypal") {
    return "customers.entries.payments.autopay_on_paypal";
  }
  if (e.action === "invoices.draft_made" && typeof e.details.minutes === "number" && e.details.minutes > 0) {
    return "customers.entries.invoices.draft_made_time";
  }
  const [area, verb] = e.action.split(".");
  let key = "";
  if (area === "customers") {
    key = `customers.entries.${verb}`;
  } else if (area === "invoices") {
    const titled = `customers.entries.invoicesTitled.${verb}`;
    key = text(e.details.title) && te(titled) ? titled : `customers.entries.invoices.${verb}`;
  } else if (area === "quotes") {
    key = `customers.entries.quotes.${verb}`;
  } else if (area === "portal") {
    key = `customers.entries.portal.${verb}`;
  } else if (area === "payments" || area === "subscriptions" || area === "credit_notes") {
    key = `customers.entries.${area}.${verb}`;
  }
  return verb && te(key) ? key : "customers.entries.other";
}
</script>

<template>
  <ul class="bc-tl">
    <li v-for="e in entries" :key="e.id" :class="entryTone(e)">
      <I18nT :keypath="keypath(e)" scope="global">
        <template #who>
          <template v-if="e.actor_kind === 'customer'">{{ e.actor_name }}</template>
          <b v-else>{{ e.actor_name }}</b>
        </template>
        <template #fields>{{ fields(e) }}</template>
        <template #note>{{ text(e.details.note) }}</template>
        <template #title>{{ text(e.details.title) }}</template>
        <template #total>{{ total(e) }}</template>
        <template #number
          ><span class="text-nowrap">{{ number(e) }}</span></template
        >
        <template #invoice
          ><span class="text-nowrap">{{ text(e.details.invoice) }}</span></template
        >
        <template #day>{{ day(e) }}</template>
        <template #when>{{ when(e) }}</template>
        <template #to>{{ text(e.details.to) }}</template>
        <template #person>{{ text(e.details.person) }}</template>
        <template #does>{{ does(e) }}</template>
        <template #subscription>{{ text(e.details.subscription) || text(e.details.name) }}</template>
        <template #amount>{{ amount(e) }}</template>
        <template #left>{{ amount(e, "left") }}</template>
        <template #provider>{{ e.actor_name }}</template>
        <template #how>{{ how(e) }}</template>
        <template #action>{{ e.action }}</template>
        <template #hours>{{ projectWords.hours(Number(e.details.minutes)) }}</template>
      </I18nT>
      <span class="when">{{ startSentence(dayAndTime(e.occurred_at)) }}</span>
    </li>
  </ul>
</template>
