<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import type { HistoryEntry } from "@/features/invoices/api";
import type { Standing } from "@/features/quotes/api";
import { businessDay, calendarDay, dayAndTime, daysApart } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// Where it stands, as the drawing's timeline: what was done with a quote, the latest first. It was written by somebody;
// sent, to the first address and how many more, by whoever sent it; sent again, changed or not, and extended with a
// new last day; viewed by whoever first opened it after each send; and reminded of, by how long it had left. The latest
// send says so when nobody has viewed it since. A quote run out has the day it ran out at the top, in the warning
// colour, which nothing records: it is worked out as the quote is read.
const props = defineProps<{ entries: HistoryEntry[]; status: Standing; validUntil: string }>();
const { t } = useI18n();

const text = (v: unknown): string => (typeof v === "string" ? v : "");
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x) => typeof x === "string") : []);

// to is the addresses a send went to: the first, and how many more.
function to(e: HistoryEntry): string {
  const all = strings(e.details.to);
  return all.length > 1
    ? t("quotes.stands.toMany", { first: all[0], n: all.length - 1 }, all.length - 1)
    : (all[0] ?? "");
}

// left is how long a quote had when it was reminded of it: from the day the reminder went, where the business is, as its
// last day is a day there, to that day.
function left(e: HistoryEntry): string {
  const until = text(e.details.valid_until);
  if (!until) {
    return "";
  }
  const n = daysApart(businessDay(e.occurred_at), until);
  return n === 7 ? t("quotes.stands.week") : t("quotes.stands.left", { n: Math.max(n, 0) }, Math.max(n, 0));
}

const SENT = new Set(["quotes.sent", "quotes.sent_again", "quotes.extended"]);

function said(e: HistoryEntry, unseen: boolean): string {
  const who = e.actor_name;
  let line: string;
  switch (e.action) {
    case "quotes.draft_made":
      return t("quotes.stands.written", { who });
    case "quotes.sent":
      line = t("quotes.stands.sent", { to: to(e), who });
      break;
    case "quotes.sent_again":
      line = t("quotes.stands.sentAgain", { to: to(e), who });
      break;
    case "quotes.extended":
      line = t("quotes.stands.extended", { to: to(e), who, date: calendarDay(text(e.details.valid_until)) });
      break;
    case "quotes.viewed":
      return t("quotes.stands.viewed", { who });
    case "quotes.reminded": {
      const l = left(e);
      return e.actor_kind === "staff"
        ? t("quotes.stands.remindedBy", { who, left: l })
        : t("quotes.stands.reminded", { left: l });
    }
    default:
      return "";
  }
  return unseen ? t("quotes.stands.notViewed", { line }) : line;
}

const lines = computed(() => {
  // The latest send is unseen while no view came after it, which, the latest first, comes before it.
  const latest = props.entries.findIndex((e) => SENT.has(e.action));
  const seen = props.entries.slice(0, Math.max(latest, 0)).some((e) => e.action === "quotes.viewed");
  const out = props.entries.flatMap((e, i) => {
    const words = said(e, i === latest && !seen);
    return words
      ? [{ words, when: startSentence(dayAndTime(e.occurred_at)), tone: e.action === "quotes.viewed" ? "accent" : "" }]
      : [];
  });
  if (props.status === "expired") {
    out.unshift({ words: t("quotes.stands.ranOut"), when: calendarDay(props.validUntil), tone: "warn" });
  }
  return out;
});
</script>

<template>
  <ul class="bc-tl">
    <li v-for="(l, i) in lines" :key="i" :class="l.tone">
      {{ l.words }}<span class="when">{{ l.when }}</span>
    </li>
  </ul>
</template>
