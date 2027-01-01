<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import type { HistoryEntry } from "@/features/invoices/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { APPROVE, useTriesWords } from "@/features/payments/composables/useTriesWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// What happened to an invoice, the latest first, as the drawing's History card says it: made, sent (in blue), viewed by
// whoever opened their link, sent again, a fresh link asked for, reminded (in amber once it is overdue), a bank payment
// started (in blue: how much it brings, and from which bank), paid (in green: how much of a payment went to it, and how
// the payment came), which a bank payment is once it clears, a bank payment returned (in red), refunded (in amber: how
// much came off it, of which payment), paid from the customer's account credit (in green: how much, and who applied it,
// or that it came off as the invoice was sent), and voided (in red), each with when under it. One BillCycle sent later
// says who scheduled it, and a reminder somebody sent says who did. A change to it while it was a draft, and its sending
// scheduled or called off, are left out: the invoice as sent is what the page is about, and Activity keeps every change.
//
// One made from a project's time says so, as drawn, and one of a fixed price's milestone names the milestone, which is
// not drawn.
//
// Autopay's work at it is there too: a payment it made says "(autopay)", as drawn; each try the bank declined is in red,
// in the bank's words, or BillCycle's for a payment the bank wanted the customer to approve; and autopay giving up
// after the last try (in red) and a new card asked for (in blue), which are not drawn, say what became of the invoice
// and whom staff asked.
//
// So are its late fees: each added (in amber), with the rule it was worked out by, as drawn, and each staff removed,
// with who did, which is not drawn.
const props = defineProps<{ entries: HistoryEntry[]; number: string; currency: string }>();
const { t, te } = useI18n();
const payWords = usePaymentWords();
const triesWords = useTriesWords();
const taxWords = useTaxWords();

const TONES: Record<string, string> = {
  "invoices.sent": "accent",
  "invoices.sent_again": "accent",
  "invoices.link_renewed": "accent",
  "invoices.voided": "danger",
  "payments.recorded": "ok",
  "payments.paid_online": "ok",
  "payments.bank_started": "accent",
  "payments.cleared": "ok",
  "payments.returned": "danger",
  "payments.refunded": "warn",
  "payments.dispute_reversed": "ok",
  "payments.credit_applied": "ok",
  "payments.autopay_declined": "danger",
  "payments.autopay_gave_up": "danger",
  "payments.autopay_asked": "accent",
  "invoices.late_fee_added": "warn",
};

// The entries of a payment that say "(autopay)" when autopay made it, by their words under invoices.history.autopay: the
// payment made, which a bank payment is once it clears, and a bank payment started.
const AUTOPAID: Record<string, string> = {
  "payments.paid_online": "paid",
  "payments.cleared": "paid",
  "payments.bank_started": "started",
};

// The words under invoices.history that name no action of an invoice's own.
const NOT_ACTIONS = new Set([
  "toMore",
  "payment",
  "charged",
  "bankStarted",
  "bankStartedCharged",
  "bankReturned",
  "refund",
  "refundStopsAutopay",
  "refundDisputeLost",
  "refundDisputeLostStopsAutopay",
  "disputeReversed",
  "creditApplied",
  "creditAtSend",
  "autopay",
  "lateFeeAdded",
  "lateFeeAddedFixed",
  "lateFeeRule",
  "lateFeeRemoved",
  "fromTime",
  "fromMilestone",
]);

// What an entry's details hold is whatever its action recorded, so each is read for the type it should be.
const text = (v: unknown): string => (typeof v === "string" ? v : "");
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x) => typeof x === "string") : []);
const days = (v: unknown): number => (typeof v === "number" && Number.isInteger(v) && v >= 0 ? v : -1);

// tone is an entry's dot: a reminder after the due date is amber, as the drawing has it, and one before it plain.
const tone = (e: HistoryEntry): string =>
  e.action === "invoices.reminded" ? (e.details.step === "after" ? "warn" : "") : (TONES[e.action] ?? "");

// to is whom it went to, by the first address and how many others: "billing@kestrel.example and 1 other".
function to(v: unknown): string {
  const all = strings(v);
  return all.length > 1
    ? t("invoices.history.toMore", { first: all[0], n: all.length - 1 }, all.length - 1)
    : (all[0] ?? "");
}

// share is how much of a payment went to this invoice, or of a refund came off it, which the entry lists by number
// among the invoices, in the payment's currency; null for an entry that lists none of this invoice's.
function share(e: HistoryEntry): string | null {
  const found = (Array.isArray(e.details.invoices) ? e.details.invoices : []).find(
    (x): x is { number: string; amount: number } =>
      typeof x === "object" && x !== null && x.number === props.number && typeof x.amount === "number",
  );
  return found ? payWords.amount(found.amount, text(e.details.currency) || props.currency) : null;
}

// how is the card or bank account an entry names, or how a payment by hand came: "Visa ••4242".
const how = (e: HistoryEntry): string =>
  payWords.how({
    method: text(e.details.method),
    reference: text(e.details.reference),
    card: text(e.details.card),
    bank: text(e.details.bank),
    last4: text(e.details.last4),
  });

// paid is what a payment says of the invoice: how much of it went here, and how it came, by its card or its bank for
// one paid online, in the words key gives, a bank payment's start saying it started and its return that it came back
// (the share it brought, which it no longer does), and one staff charged to the customer's saved card or bank account
// saying who charged it; refunded, how much of a refund came off it, and of which payment. One that lists no share of
// this invoice says nothing: a refund of a payment that paid several can come off the others alone.
function paid(e: HistoryEntry, key: string): string {
  const amount = share(e);
  return amount ? t(key, { amount, how: how(e), who: e.actor_name }) : "";
}
// refunded is what a refund gave back of a payment towards the invoice, or what the payment's lost dispute took back,
// and that autopay no longer charges the invoice when that left it owed while autopay was still to charge it, which
// the entry marks against it.
function refunded(e: HistoryEntry): string {
  const amount = share(e);
  if (!amount) {
    return "";
  }
  const stops = (Array.isArray(e.details.invoices) ? e.details.invoices : []).some(
    (x) => typeof x === "object" && x !== null && x.number === props.number && x.autopay === "stopped",
  );
  const lost = e.details.reason === "dispute_lost";
  const key = lost
    ? stops
      ? "invoices.history.refundDisputeLostStopsAutopay"
      : "invoices.history.refundDisputeLost"
    : stops
      ? "invoices.history.refundStopsAutopay"
      : "invoices.history.refund";
  return t(key, { amount, payment: text(e.details.number) });
}

// reversed is what a payment's lost dispute, decided for the business after all, paid the invoice again; nothing for
// one whose money was left to record by hand, which paid no invoice.
function reversed(e: HistoryEntry): string {
  const amount = share(e);
  return amount ? t("invoices.history.disputeReversed", { amount, payment: text(e.details.number) }) : "";
}

// credited is what account credit applied to the invoice says: how much it paid, and who applied it, or that it came
// off as the invoice was sent.
function credited(e: HistoryEntry): string {
  if (typeof e.details.amount !== "number") {
    return "";
  }
  const amount = payWords.amount(e.details.amount, text(e.details.currency) || props.currency);
  return e.details.how === "sent"
    ? t("invoices.history.creditAtSend", { amount })
    : t("invoices.history.creditApplied", { amount, who: e.actor_name });
}

// fee is what a late fee's entry says: added, how much, by the rule it was worked out by, its percent and the smallest
// fee, "(1.5%, at least $25.00)", or the percent alone when the rule had no smallest, and a fixed fee as itself; and
// removed, how much, and who removed it. The amount is the fee before any tax on it, as the sheet prints it.
function fee(e: HistoryEntry): string {
  if (typeof e.details.amount !== "number") {
    return "";
  }
  const currency = text(e.details.currency) || props.currency;
  const amount = payWords.amount(e.details.amount, currency);
  if (e.action === "invoices.late_fee_removed") {
    return t("invoices.history.lateFeeRemoved", { amount, who: e.actor_name });
  }
  const rate = typeof e.details.rate === "number" ? e.details.rate : 0;
  const least = typeof e.details.smallest === "number" ? e.details.smallest : 0;
  if (rate === 0) {
    return t("invoices.history.lateFeeAddedFixed", { amount });
  }
  const percent = taxWords.percent(String(rate / 1000));
  const rule =
    least > 0 ? t("invoices.history.lateFeeRule", { percent, least: payWords.amount(least, currency) }) : percent;
  return t("invoices.history.lateFeeAdded", { amount, rule });
}

// tried is what autopay's try at the invoice came to, in the bank's words, or BillCycle's when the bank wanted the
// customer to approve the payment, and who tried it now when staff did, which follows the bank's sentence, or the word
// alone when the bank gave no reason.
function tried(e: HistoryEntry): string {
  const reason = triesWords.reason({
    code: text(e.details.code),
    reason: text(e.details.reason),
    method: text(e.details.method),
  });
  const result = reason
    ? t("invoices.history.autopay.declined", { how: how(e), reason })
    : t("invoices.history.autopay.declinedBare", { how: how(e) });
  if (e.details.charged !== true) {
    return result;
  }
  return t(reason ? "autopayTries.triedBy" : "autopayTries.triedByBare", { result, who: e.actor_name });
}

// asked is staff asking the customer for another, by what autopay could not charge: a new card, another bank account,
// or that the PayPal account be updated; or, after a try the bank wanted them to approve, to pay the invoice from its
// link.
function asked(e: HistoryEntry): string {
  const said = { who: e.actor_name, to: text(e.details.to) };
  if (e.details.code === APPROVE) {
    return t("invoices.history.autopay.askedToPay", said);
  }
  if (e.details.method === "paypal") {
    return t("invoices.history.autopay.askedPayPal", said);
  }
  return e.details.method === "bank_account"
    ? t("invoices.history.autopay.askedBank", said)
    : t("invoices.history.autopay.asked", said);
}

// said is what the card says of an entry, or "" for one it leaves out.
function said(e: HistoryEntry): string {
  const charged = e.details.charged === true;
  const autopaid = AUTOPAID[e.action];
  if (autopaid && e.details.autopay === true) {
    return paid(e, `invoices.history.autopay.${autopaid}${charged ? "Now" : ""}`);
  }
  switch (e.action) {
    case "payments.autopay_declined":
      return tried(e);
    case "payments.autopay_gave_up":
      return e.details.state === "uncollectible"
        ? t("invoices.history.autopay.gaveUpUncollectible")
        : t("invoices.history.autopay.gaveUpKept");
    case "payments.autopay_asked":
      return asked(e);
    case "invoices.late_fee_added":
    case "invoices.late_fee_removed":
      return fee(e);
  }
  if (e.action === "payments.paid_online" && charged) {
    return paid(e, "invoices.history.charged");
  }
  if (e.action === "payments.recorded" || e.action === "payments.paid_online" || e.action === "payments.cleared") {
    return paid(e, "invoices.history.payment");
  }
  if (e.action === "payments.bank_started") {
    return paid(e, charged ? "invoices.history.bankStartedCharged" : "invoices.history.bankStarted");
  }
  if (e.action === "payments.returned") {
    return paid(e, "invoices.history.bankReturned");
  }
  if (e.action === "payments.refunded") {
    return refunded(e);
  }
  if (e.action === "payments.dispute_reversed") {
    return reversed(e);
  }
  if (e.action === "payments.credit_applied") {
    return credited(e);
  }
  const verb = e.action.startsWith("invoices.") ? e.action.slice("invoices.".length) : "";
  const key = `invoices.history.${verb}`;
  if (verb === "reminded") {
    // One after the due date is a day after it at least; one before it, on the day itself at the latest.
    const after = e.details.step === "after";
    const n = days(e.details.days);
    if (n < (after ? 1 : 0)) {
      return "";
    }
    const by = e.actor_kind === "staff" ? "By" : "";
    return t(`invoices.history.reminded${after ? "After" : "Before"}${by}`, { n, who: e.actor_name }, n);
  }
  if (!verb || NOT_ACTIONS.has(verb) || !te(key)) {
    return "";
  }
  if (verb === "draft_made" && text(e.details.subscription)) {
    return t("invoices.history.issuedByRun", { name: text(e.details.subscription) });
  }
  if (verb === "draft_made" && text(e.details.milestone)) {
    return t("invoices.history.fromMilestone", { who: e.actor_name, milestone: text(e.details.milestone) });
  }
  if (verb === "draft_made" && text(e.details.project)) {
    return t("invoices.history.fromTime", { who: e.actor_name });
  }
  if (verb === "sent" && text(e.details.scheduled_by)) {
    return t("invoices.sentAsScheduled", { to: to(e.details.to), name: text(e.details.scheduled_by) });
  }
  return t(key, {
    who: e.actor_name,
    to: to(e.details.to),
    why: text(e.details.reason),
    email: text(e.details.email),
  });
}
</script>

<template>
  <ul class="bc-tl">
    <template v-for="(e, i) in entries" :key="i">
      <li v-if="said(e)" :class="tone(e)">
        {{ said(e) }}<span class="when">{{ startSentence(dayAndTime(e.occurred_at)) }}</span>
      </li>
    </template>
  </ul>
</template>
