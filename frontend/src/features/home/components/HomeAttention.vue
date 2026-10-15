<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, type RouteLocationRaw } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import { useLoad } from "@/composables/useLoad";
import { getEmails } from "@/features/emails/api";
import { useEmailWords } from "@/features/emails/composables/useEmailWords";
import type { Attention, DisputeNote } from "@/features/home/api";
import { getEvents } from "@/features/payment-events/api";
import { useEventWords } from "@/features/payment-events/composables/useEventWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { useFailedEventsStore } from "@/stores/failedEvents";
import { calendarDay, monthName, relativeDay } from "@/utils/dates";
import { money } from "@/utils/money";

// What needs somebody today, as the drawing lists it: a row for each thing with what it is, a line on it, and the one
// button that deals with it, under a red badge with how many there are. As far as BillCycle goes yet, that is first, as
// the drawing has it, an invoice autopay could not charge, retrying or given up on after its last try, whose rest lead
// to Payments' Failed tab; then a payment the card holder's bank disputed in the last three weeks, the latest first,
// for a role that may give money back: the Admins and Billing whom the drawing says a dispute's event tells, and after
// them, for the same roles, a payment whose dispute was lost over the same weeks, its money gone back to the card
// holder and its invoices owed again, the latest first, by the day the loss was recorded on, and what the end of a
// dispute told them to look into over the same weeks, the latest first: a lost dispute reversed, its money back, in
// green when BillCycle put it back and in amber when it is to record by hand, and one lost for more than was left of
// the payment, which took no more off it than was left and which they check at the provider, as it usually gives
// back what was refunded before, or lost in another currency than the payment's, which took nothing off it, in red;
// an invoice
// more than 30 days overdue, the longest overdue first, with the reminders it has had; a late fee added in the last two
// weeks that stands on an invoice still owed, the newest first, as the drawing words it, so that somebody sees what the
// morning added before the customer asks; a scheduled send that could not be made, which the drawing does not show, as the nearest of its failures; a subscription its customer cancelled that
// is yet to end, the soonest to end first, as the drawing words it, with what it bills, the day it ends and the month
// of the invoice it leaves to pay, whose Open opens the subscription; a bank payment clearing, the earliest started
// first, as the drawing has it, whose See leads to the payments clearing, so that nobody asks for money already on its
// way; and, for a role that may read the records, a payment event that ran out of tries, the latest first, whose Replay
// opens it beside Payment events (Open, for a role that may only read it), and an email that failed which nobody has
// dealt with. Each kind lists five, then a row for the rest, leading to their list. The drawing lists no dispute: its
// row opens the payment, whose trail leads to the dispute's event and on to the provider, where a dispute is answered,
// and the rest of them lead to Payment events, searched for disputes, there being no list of disputed payments, as do
// the rest of the disputes lost and of what disputes told; the rest of the late fees lead to the overdue invoices, which
// hold them all.
//
// The events and the emails are asked for here, as the home page's own answer carries only what every role may see;
// what they count is the rail's count too. With nothing to show, the card says what was looked at, and, as drawn, that
// BillCycle runs the next invoices on its own while any subscription is to run (runs).
const props = withDefaults(defineProps<{ attention: Attention; runs?: boolean }>(), { runs: false });
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const words = useEmailWords();
const eventWords = useEventWords();
const paymentWords = usePaymentWords();
const subscriptionWords = useSubscriptionWords();
const tries = useTriesWords();
const failedEmails = useFailedEmailsStore();
const failedEvents = useFailedEventsStore();

// The kinds the server lists in full are cut to this many, as it cuts the overdue invoices.
const LISTED = 5;

interface Row {
  key: string;
  tone: string;
  icon: string;
  what: string;
  detail: string;
  label: string;
  to: RouteLocationRaw;
}

const mayReadRecords = computed(() => session.can("records.read"));
const mayAnswerDisputes = computed(() => session.can("payments.refund"));
const emails = useLoad(() => getEmails({ status: "failed", limit: LISTED }));
const events = useLoad(() => getEvents({ status: "failed", limit: LISTED }));
onMounted(async () => {
  if (mayReadRecords.value) {
    await Promise.all([emails.load(), events.load()]);
    if (emails.data.value) {
      failedEmails.heard(emails.data.value.counts.failed);
    }
    if (events.data.value) {
      failedEvents.heard(events.data.value.counts.failed);
    }
  }
});

// The icon and colour of each kind of row, and of the row for the rest of it.
const AUTOPAY = { tone: "text-danger", icon: "credit-card" };
const DISPUTED = { tone: "text-danger", icon: "shield-exclamation" };
const REVERSED = { tone: "text-success", icon: "shield-check" };
const BY_HAND = { tone: "text-warning", icon: "shield-exclamation" };
const OVERDUE = { tone: "text-danger", icon: "exclamation-octagon" };
const LATE_FEE = { tone: "text-warning", icon: "hourglass-split" };
const NOT_SENT = { tone: "text-danger", icon: "send-exclamation" };
const CANCELLED = { tone: "text-warning", icon: "calendar-x" };
const CLEARING = { tone: "text-primary", icon: "bank" };
const EVENT = { tone: "text-danger", icon: "lightning-charge" };
const EMAIL = { tone: "text-warning", icon: "envelope-exclamation" };

const rows = computed<Row[]>(() => {
  const a = props.attention;
  const out: Row[] = [];
  for (const f of a.autopay) {
    const retrying = f.state === "retrying";
    const times = tries.times(f.tries);
    const declined = !retrying
      ? t(f.state === "uncollectible" ? "home.autopayUncollectible" : "home.autopayDeclined", { times })
      : f.next
        ? t("home.autopayNext", { times, day: calendarDay(f.next) })
        : t("home.autopayDeclined", { times });
    out.push({
      key: `autopay-${f.number}`,
      ...AUTOPAY,
      what: t(retrying ? "home.autopayFailed" : "home.autopayGaveUp", { customer: f.customer.name }),
      detail: [
        f.number,
        money(f.amount, f.currency, locale.value),
        declined,
        !retrying && f.paused ? t("home.autopayPaused") : "",
      ]
        .filter(Boolean)
        .join(" · "),
      label: t("home.open"),
      to: { name: "admin-invoice", params: { number: f.number } },
    });
  }
  if (a.more_autopay > 0) {
    out.push(
      rest("autopay", AUTOPAY, t("home.moreAutopay", a.more_autopay), {
        name: "admin-payments",
        query: { show: "failed" },
      }),
    );
  }
  if (mayAnswerDisputes.value) {
    for (const d of a.disputed) {
      out.push({
        key: `disputed-${d.number}`,
        ...DISPUTED,
        what: t("home.disputed", { customer: d.customer.name }),
        detail: t("home.disputedDetail", {
          number: d.number,
          amount: money(d.amount, d.currency, locale.value),
          when: relativeDay(d.disputed_at),
        }),
        label: t("home.open"),
        to: { name: "admin-payment", params: { number: d.number } },
      });
    }
    if (a.more_disputed > 0) {
      out.push(
        rest("disputed", DISPUTED, t("home.moreDisputed", a.more_disputed), {
          name: "admin-payment-events",
          query: { q: "dispute" },
        }),
      );
    }
    for (const d of a.lost_disputes) {
      out.push({
        key: `lost-${d.number}`,
        ...DISPUTED,
        what: t("home.disputeLost", { customer: d.customer.name }),
        detail: t("home.disputeLostDetail", {
          number: d.number,
          amount: money(d.amount, d.currency, locale.value),
          when: calendarDay(d.lost_on),
        }),
        label: t("home.open"),
        to: { name: "admin-payment", params: { number: d.number } },
      });
    }
    if (a.more_lost_disputes > 0) {
      out.push(
        rest("lost", DISPUTED, t("home.moreDisputesLost", a.more_lost_disputes), {
          name: "admin-payment-events",
          query: { q: "dispute" },
        }),
      );
    }
    for (const n of a.dispute_notes) {
      out.push({
        ...disputeNote(n),
        label: t("home.open"),
        to: { name: "admin-payment", params: { number: n.number } },
      });
    }
    if (a.more_dispute_notes > 0) {
      out.push(
        rest("notes", DISPUTED, t("home.moreDisputeNotes", a.more_dispute_notes), {
          name: "admin-payment-events",
          query: { q: "dispute" },
        }),
      );
    }
  }
  for (const inv of a.overdue) {
    out.push({
      key: `overdue-${inv.number}`,
      ...OVERDUE,
      what: t("home.farOverdue", { customer: inv.customer.name, days: inv.days }),
      detail: t("home.farOverdueDetail", {
        number: inv.number,
        amount: money(inv.total, inv.currency, locale.value),
        reminders: t("home.reminders", inv.reminders),
      }),
      label: t("home.open"),
      to: { name: "admin-invoice", params: { number: inv.number } },
    });
  }
  if (a.more_overdue > 0) {
    out.push(
      rest("overdue", OVERDUE, t("home.moreOverdue", a.more_overdue), {
        name: "admin-invoices",
        query: { status: "overdue" },
      }),
    );
  }
  for (const f of a.late_fees) {
    out.push({
      key: `late-fee-${f.number}`,
      ...LATE_FEE,
      what: t("home.lateFee", { customer: f.customer.name }),
      detail: t("home.lateFeeDetail", {
        number: f.number,
        amount: money(f.amount, f.currency, locale.value),
        day: calendarDay(f.added_on),
        overdue: t("home.daysOverdue", f.days),
      }),
      label: t("home.open"),
      to: { name: "admin-invoice", params: { number: f.number } },
    });
  }
  if (a.more_late_fees > 0) {
    out.push(
      rest("late-fees", LATE_FEE, t("home.moreLateFees", a.more_late_fees), {
        name: "admin-invoices",
        query: { status: "overdue" },
      }),
    );
  }
  for (const n of a.not_sent.slice(0, LISTED)) {
    out.push({
      key: `not-sent-${n.invoice_id}`,
      ...NOT_SENT,
      what: t("home.notSent", { customer: n.customer.name }),
      detail: n.problem,
      label: t("home.open"),
      to: { name: "admin-invoice-draft", params: { id: String(n.invoice_id) } },
    });
  }
  if (a.not_sent.length > LISTED) {
    out.push(
      rest("not-sent", NOT_SENT, t("home.moreNotSent", a.not_sent.length - LISTED), {
        name: "admin-invoices",
        query: { status: "draft" },
      }),
    );
  }
  for (const c of a.cancelled) {
    const s = c.subscription;
    const said = [
      s.name,
      subscriptionWords.amountPer(s.amount, s.currency, s),
      t("home.cancelledEnds", { day: calendarDay(c.ends_on) }),
    ];
    if (c.owed?.run_on) {
      said.push(t("home.cancelledOwed", { month: monthName(c.owed.run_on) }));
    }
    out.push({
      key: `cancelled-${s.id}`,
      ...CANCELLED,
      what: t("home.cancelled", { customer: c.customer.name }),
      detail: said.join(" · "),
      label: t("home.open"),
      to: { name: "admin-subscription", params: { id: String(s.id) } },
    });
  }
  if (a.more_cancelled > 0) {
    out.push(
      rest("cancelled", CANCELLED, t("home.moreCancelled", a.more_cancelled), {
        name: "admin-subscriptions",
        query: { status: "cancelled" },
      }),
    );
  }
  // Every row of the payments clearing leads to them all, on Payments' Clearing tab, as the drawing's does.
  const clearing: RouteLocationRaw = { name: "admin-payments", query: { show: "pending" } };
  for (const c of a.clearing) {
    out.push({
      key: `clearing-${c.number}`,
      ...CLEARING,
      what: t("home.clearing", { customer: c.customer.name }),
      detail: t("home.clearingDetail", {
        amount: money(c.amount, c.currency, locale.value),
        bank: c.bank ? paymentWords.bank(c.bank, c.last4) : t("home.someBank"),
        when: calendarDay(c.started_on),
      }),
      label: t("home.see"),
      to: clearing,
    });
  }
  if (a.more_clearing > 0) {
    out.push(rest("clearing", CLEARING, t("home.moreClearing", a.more_clearing), clearing));
  }
  const failed = events.data.value;
  for (const e of failed?.items ?? []) {
    out.push({
      key: `event-${e.provider}-${e.event}`,
      ...EVENT,
      what: t("home.eventFailed"),
      detail: [eventWords.provider(e.provider), e.type, eventWords.about(e)].filter(Boolean).join(" · "),
      label: session.can("records.resend") ? t("home.replay") : t("home.open"),
      to: { name: "admin-payment-events", params: { event: e.event } },
    });
  }
  if (failed && failed.counts.failed > failed.items.length) {
    out.push(
      rest("events", EVENT, t("home.moreEvents", failed.counts.failed - failed.items.length), {
        name: "admin-payment-events",
        query: { status: "failed" },
      }),
    );
  }
  const page = emails.data.value;
  for (const e of page?.items ?? []) {
    out.push({
      key: `email-${e.id}`,
      ...EMAIL,
      what: t("home.emailFailed", { kind: words.kind(e.template) }),
      detail: [e.customer?.name ?? e.to_name, e.to_address, e.last_error].filter(Boolean).join(" · "),
      label: t("home.fix"),
      to: { name: "admin-emails", query: { status: "failed", email: String(e.id) } },
    });
  }
  if (page && page.counts.failed > page.items.length) {
    out.push(
      rest("emails", EMAIL, t("home.moreEmails", page.counts.failed - page.items.length), {
        name: "admin-emails",
        query: { status: "failed" },
      }),
    );
  }
  return out;
});

// rest is the row for the rest of a kind, leading to the list that holds them all.
// disputeNote is the row for what the end of a payment's dispute told staff to look into, but for its button: its look,
// what it is and the line on it, by its kind.
function disputeNote(n: DisputeNote): Omit<Row, "label" | "to"> {
  const said = {
    number: n.number,
    amount: money(n.amount, n.currency, locale.value),
    when: relativeDay(n.at),
  };
  const key = `note-${n.kind}-${n.number}-${n.at}`;
  switch (n.kind) {
    case "reversed":
      return {
        key,
        ...REVERSED,
        what: t("home.disputeReversed", { customer: n.customer.name }),
        detail: t("home.disputeReversedDetail", said),
      };
    case "reversed_by_hand":
      return {
        key,
        ...BY_HAND,
        what: t("home.disputeReversed", { customer: n.customer.name }),
        detail: t("home.disputeReversedByHandDetail", said),
      };
    case "over":
      return {
        key,
        ...DISPUTED,
        what: t("home.disputeOver", { customer: n.customer.name }),
        detail: t("home.disputeOverDetail", { ...said, provider: eventWords.provider(n.provider) }),
      };
    default:
      return {
        key,
        ...DISPUTED,
        what: t("home.disputeCurrency", { customer: n.customer.name }),
        detail: t("home.disputeCurrencyDetail", said),
      };
  }
}

function rest(kind: string, look: { tone: string; icon: string }, what: string, to: RouteLocationRaw): Row {
  return { key: `rest-${kind}`, ...look, what, detail: "", label: t("home.seeAll"), to };
}

// How many things need somebody, the rest of each kind counted in.
const count = computed(() => {
  const a = props.attention;
  return (
    a.autopay.length +
    a.more_autopay +
    (mayAnswerDisputes.value
      ? a.disputed.length +
        a.more_disputed +
        a.lost_disputes.length +
        a.more_lost_disputes +
        a.dispute_notes.length +
        a.more_dispute_notes
      : 0) +
    a.overdue.length +
    a.more_overdue +
    a.late_fees.length +
    a.more_late_fees +
    a.not_sent.length +
    a.cancelled.length +
    a.more_cancelled +
    a.clearing.length +
    a.more_clearing +
    (events.data.value?.counts.failed ?? 0) +
    (emails.data.value?.counts.failed ?? 0)
  );
});
// Nothing to show is said once the events and the emails have been asked, so that the card does not say all is well
// and then list a failure; and it says every email was delivered and no event waits only when both were read.
const answered = (l: { data: { value: unknown }; error: { value: string } }): boolean =>
  l.data.value !== null || l.error.value !== "";
const settled = computed(() => !mayReadRecords.value || (answered(emails) && answered(events)));
const clearWords = computed(() => {
  const clear = emails.data.value && events.data.value ? t("home.attentionClearAll") : t("home.attentionClearInvoices");
  return props.runs ? t("home.attentionRuns", { clear }) : clear;
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>
          {{ t("home.attention")
          }}<span v-if="count > 0" class="badge rounded-pill text-bg-danger ms-1">{{ count }}</span>
        </h2>
      </div>
    </div>
    <ul v-if="rows.length > 0" class="list-group list-group-flush">
      <li v-for="row in rows" :key="row.key" class="list-group-item d-flex align-items-start gap-3 py-3">
        <i :class="['bi', `bi-${row.icon}`, 'flex-none', 'mt-1', row.tone]" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ row.what }}</div>
          <div v-if="row.detail" class="small text-body-secondary">{{ row.detail }}</div>
        </div>
        <RouterLink :to="row.to" class="btn btn-outline-secondary btn-sm">{{ row.label }}</RouterLink>
      </li>
    </ul>
    <EmptyState v-else-if="settled" :title="t('home.attentionClear')" :level="3">{{ clearWords }}</EmptyState>
  </div>
</template>
