<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import type { HistoryEntry } from "@/features/invoices/api";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// What happened to an invoice, the latest first, as the drawing's History card says it: made, sent (in blue), viewed by
// whoever opened their link, sent again, a fresh link asked for, reminded (in amber once it is overdue), and voided (in
// red), each with when under it. One BillCycle sent later says who scheduled it, and a reminder somebody sent says who
// did. A change to it while it was a draft,
// and its sending scheduled or called off, are left out: the invoice as sent is what the page is about, and Activity
// keeps every change.
defineProps<{ entries: HistoryEntry[] }>();
const { t, te } = useI18n();

const TONES: Record<string, string> = {
  "invoices.sent": "accent",
  "invoices.sent_again": "accent",
  "invoices.link_renewed": "accent",
  "invoices.voided": "danger",
};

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

// said is what the card says of an entry, or "" for one it leaves out.
function said(e: HistoryEntry): string {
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
  if (!verb || verb === "toMore" || !te(key)) {
    return "";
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
