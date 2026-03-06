<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";

import type { Entry } from "@/features/customers/api";
import { dayAndTime, wallTime } from "@/utils/dates";
import { money } from "@/utils/money";
import { startSentence } from "@/utils/words";

// What happened with a customer, newest first, as a line each with when under it: who did it, in bold for a member of
// staff or BillCycle itself and plainly for the customer, and what they did. The dot beside an entry is green for one
// that adds or brings back, amber for one that takes away or calls off a send, or a reminder after the due date, blue
// for an invoice sent or scheduled to be, or a way into the portal sent to the contact, and red for one voided, which
// cannot be undone, or a send that could not be made. A draft invoice is said by what it comes to, and a sent one by its
// number; each by what it is for when it says. A send later is said by when it goes, as a day and a time where the
// business is; an invitation or a sign-in link by the address it went to.
defineProps<{ entries: Entry[] }>();
const { t, te, locale } = useI18n();

const TONES: Record<string, string> = {
  "customers.added": "ok",
  "customers.restored": "ok",
  "customers.archived": "warn",
  "invoices.draft_deleted": "warn",
  "invoices.sent": "accent",
  "invoices.sent_again": "accent",
  "invoices.voided": "danger",
  "invoices.scheduled": "accent",
  "invoices.unscheduled": "warn",
  "invoices.not_sent": "danger",
  "portal.invited": "accent",
  "portal.link_sent": "accent",
  // Amber, as the strip staff look through is: somebody saw the customer's portal who is not the customer.
  "portal.viewed": "warn",
};

const text = (value: unknown): string => (typeof value === "string" ? value : "");

// tone is an entry's dot, by its action; a reminder's is amber once the invoice was overdue, as on its History card.
const tone = (e: Entry): string =>
  e.action === "invoices.reminded" ? (e.details.step === "after" ? "warn" : "") : (TONES[e.action] ?? "");

// fields are the fields a change names, in the words' order of them: "name, address and terms".
function fields(e: Entry): string {
  const named = Array.isArray(e.details.fields) ? e.details.fields.filter((f) => typeof f === "string") : [];
  const words = named.map((f) => (te(`customers.fields.${f}`) ? t(`customers.fields.${f}`) : f));
  return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(words);
}

// total is what an invoice came to, in its currency, as the entry recorded it.
function total(e: Entry): string {
  const [amount, currency] = [e.details.total, text(e.details.currency)];
  return typeof amount === "number" && /^[A-Z]{3}$/.test(currency) ? money(amount, currency, locale.value) : "";
}

// when is when a send later goes, as the entry recorded it: "Wed, Dec 9, 8:00 AM".
function when(e: Entry): string {
  const at = text(e.details.at);
  return /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(at) ? wallTime(at) : "";
}

// keypath is the words for the entry's action, or the words for one these words do not know yet. An invoice's are
// the ones that name what it is for when it has a title and they can.
function keypath(e: Entry): string {
  const [area, verb] = e.action.split(".");
  let key = "";
  if (area === "customers") {
    key = `customers.entries.${verb}`;
  } else if (area === "invoices") {
    const titled = `customers.entries.invoicesTitled.${verb}`;
    key = text(e.details.title) && te(titled) ? titled : `customers.entries.invoices.${verb}`;
  } else if (area === "portal") {
    key = `customers.entries.portal.${verb}`;
  }
  return verb && te(key) ? key : "customers.entries.other";
}
</script>

<template>
  <ul class="bc-tl">
    <li v-for="e in entries" :key="e.id" :class="tone(e)">
      <I18nT :keypath="keypath(e)" scope="global">
        <template #who>
          <template v-if="e.actor_kind === 'customer'">{{ e.actor_name }}</template>
          <b v-else>{{ e.actor_name }}</b>
        </template>
        <template #fields>{{ fields(e) }}</template>
        <template #note>{{ text(e.details.note) }}</template>
        <template #title>{{ text(e.details.title) }}</template>
        <template #total>{{ total(e) }}</template>
        <template #number>{{ text(e.details.number) }}</template>
        <template #when>{{ when(e) }}</template>
        <template #to>{{ text(e.details.to) }}</template>
        <template #action>{{ e.action }}</template>
      </I18nT>
      <span class="when">{{ startSentence(dayAndTime(e.occurred_at)) }}</span>
    </li>
  </ul>
</template>
