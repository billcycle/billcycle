<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import type { ComingUp } from "@/features/emails/api";
import { calendarDay, wallTime } from "@/utils/dates";
import { money } from "@/utils/money";

// What BillCycle will send in the next 14 days, as the drawing's Coming up lists it: when each goes, what it is, who
// it is to and what for, and how many emails it sends. That is the invoices scheduled to be sent, each at a day and a
// time where the business is; the reminders that go out on their own, a row for each day's step: the reminder before
// the due date, or the overdue email after it, naming the invoice when there is one ("Reminder", "Copperline
// Logistics, INV-2026-0402, due Dec 15") and counting them when there are several ("Reminders", "10 invoices due
// Dec 16"); and the subscriptions' runs that email their invoices, a row for each day, naming the customer and what the
// invoice will come to when there is one ("New invoice", "Juniper Ridge Veterinary's subscription, $45.00") and
// counting the subscriptions when there are several ("New invoices", "7 subscriptions"); and the reminders of quotes in
// their last week, a row for each quote, naming it and its last day ("Quote reminder", "Harbor & Pine Dental,
// QUO-2026-0090, valid until Dec 30").
//
// A scheduled invoice opens the email it will be sent with, a reminder of one invoice the email it will be, on the day
// it goes (its day where the business is), a day's runs the email the first will send, which the others' are but for
// whom they bill, as drawn, and a quote's reminder the email it will be; each as it will be sent, with today's figures.
// The email leads on to the draft, the invoice, the subscription or the quote. A day's reminders of several invoices
// open nothing, as drawn. What it is is the link, for the keyboard, and only the rows that open something are marked
// so. On a phone who it is to moves under what it is, and the count goes.
defineProps<{ items: ComingUp[] }>();
const { t, locale } = useI18n();
const router = useRouter();

function opening(c: ComingUp): RouteLocationRaw | null {
  if (c.kind === "invoice") {
    return { name: "admin-email-coming-invoice", params: { id: String(c.draft_id) } };
  }
  if (c.kind === "runs") {
    return { name: "admin-email-coming-run", params: { id: String(c.run.subscription.id), day: c.run.on } };
  }
  if (c.kind === "quote_reminder") {
    return { name: "admin-email-coming-quote", params: { number: c.quote.number } };
  }
  return c.number
    ? { name: "admin-email-coming-reminder", params: { number: c.number, day: c.local.slice(0, 10) } }
    : null;
}

// What it is: a scheduled invoice, a day's reminders, named for one invoice or for several, a day's runs, named for
// one new invoice or for several, or a quote's reminder.
function what(c: ComingUp): string {
  switch (c.kind) {
    case "invoice":
      return t("emails.coming.invoice");
    case "runs":
      return t("emails.coming.runs", c.runs);
    case "quote_reminder":
      return t("emails.coming.quote_reminder");
    default:
      return t(`emails.coming.${c.kind}`, c.invoices);
  }
}

// Who and what it is: "Kestrel Law, Website redesign, $2,274.12" for a scheduled invoice; for reminders the invoice
// they remind, or how many, by the day they are due; and for runs the customer whose subscription it is, with what its
// invoice will come to, or how many subscriptions; and for a quote's reminder the quote, by the last day it is valid.
function who(c: ComingUp): string {
  if (c.kind === "quote_reminder") {
    return t("emails.comingQuote", {
      customer: c.customer.name,
      number: c.quote.number,
      until: calendarDay(c.quote.valid_until),
    });
  }
  if (c.kind === "runs") {
    return c.customer
      ? t("emails.comingRun", { customer: c.customer.name, total: money(c.run.total, c.run.currency, locale.value) })
      : t("emails.comingRuns", { n: c.subscriptions }, c.subscriptions);
  }
  if (c.kind !== "invoice") {
    const due = calendarDay(c.due_on);
    return c.customer
      ? t("emails.comingReminder", { customer: c.customer.name, number: c.number, due })
      : t("emails.comingReminders", { n: c.invoices, due });
  }
  const total = money(c.total, c.currency, locale.value);
  return c.title
    ? t("emails.comingInvoice", { customer: c.customer.name, title: c.title, total })
    : t("emails.comingInvoiceUntitled", { customer: c.customer.name, total });
}

// A row is told apart by its draft, by the day and the due date its reminders share, by the day of its runs, or by
// its quote.
function key(c: ComingUp): string {
  switch (c.kind) {
    case "invoice":
      return `invoice-${c.draft_id}`;
    case "runs":
      return `runs-${c.local}`;
    case "quote_reminder":
      return `quote-${c.quote.number}`;
    default:
      return `${c.kind}-${c.local}-${c.due_on}`;
  }
}

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(c: ComingUp, event: MouseEvent): void {
  const to = opening(c);
  if (to && !(event.target as Element).closest("a, button")) {
    void router.push(to);
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0">
      <thead>
        <tr>
          <th scope="col">{{ t("emails.comingWhen") }}</th>
          <th scope="col">{{ t("emails.comingWhat") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("emails.comingWho") }}</th>
          <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("emails.comingEmails") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in items" :key="key(c)" :class="{ 'bc-row-open': opening(c) }" @click="open(c, $event)">
          <td>
            <span class="bc-num text-nowrap">{{ wallTime(c.local) }}</span>
          </td>
          <td>
            <component
              :is="opening(c) ? RouterLink : 'span'"
              :to="opening(c) ?? undefined"
              class="fw-semibold text-reset text-decoration-none"
              >{{ what(c) }}</component
            >
            <span class="bc-cell-sub d-md-none">{{ who(c) }}</span>
          </td>
          <td class="d-none d-md-table-cell">{{ who(c) }}</td>
          <td class="bc-money d-none d-sm-table-cell">{{ t("emails.comingCount", { n: c.emails }, c.emails) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
