<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import type { ComingUp } from "@/features/emails/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, wallTime } from "@/utils/dates";
import { money } from "@/utils/money";

// What BillCycle will send in the next 14 days, as the drawing's Coming up lists it: when each goes, what it is, who
// it is to and what for, and how many emails it sends. That is the invoices scheduled to be sent, each at a day and a
// time where the business is, and the reminders that go out on their own, a row for each day's step: the reminder
// before the due date, or the overdue email after it, naming the invoice when there is one ("Reminder", "Copperline
// Logistics, INV-2026-0402, due Dec 15") and counting them when there are several ("Reminders", "10 invoices due
// Dec 16").
//
// A scheduled invoice opens its draft in the editor, for a role that may write one, and a reminder of one invoice opens
// the email as it will be sent, with today's figures, on the day it goes (its day where the business is). A day's
// reminders of several invoices open nothing, as drawn. What it is is the link, for the keyboard, and only the rows that
// open something are marked so. On a phone who it is to moves under what it is, and the count goes.
defineProps<{ items: ComingUp[] }>();
const { t, locale } = useI18n();
const router = useRouter();
const session = useAdminSessionStore();

const opens = computed(() => session.can("documents.write"));
function opening(c: ComingUp): RouteLocationRaw | null {
  if (c.kind !== "invoice") {
    return c.number
      ? { name: "admin-email-coming-reminder", params: { number: c.number, day: c.local.slice(0, 10) } }
      : null;
  }
  return opens.value ? { name: "admin-invoice-draft", params: { id: String(c.draft_id) } } : null;
}

// What it is: a scheduled invoice, or a day's reminders, named for one invoice or for several.
const what = (c: ComingUp): string =>
  c.kind === "invoice" ? t("emails.coming.invoice") : t(`emails.coming.${c.kind}`, c.invoices);

// Who and what it is: "Kestrel Law, Website redesign, $2,274.12" for a scheduled invoice, and for reminders the invoice
// they remind, or how many, by the day they are due.
function who(c: ComingUp): string {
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

// A row is told apart by its draft, or by the day and the due date its reminders share.
const key = (c: ComingUp): string =>
  c.kind === "invoice" ? `invoice-${c.draft_id}` : `${c.kind}-${c.local}-${c.due_on}`;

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
