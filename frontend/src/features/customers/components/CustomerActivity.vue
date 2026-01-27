<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";

import type { Entry } from "@/features/customers/api";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// What happened with a customer, newest first, as a line each with when under it: who did it, in bold for a member of
// staff or BillCycle itself and plainly for the customer, and what they did. The dot beside an entry is green for one
// that adds or brings back, amber for one that takes away.
defineProps<{ entries: Entry[] }>();
const { t, te, locale } = useI18n();

const TONES: Record<string, string> = {
  "customers.added": "ok",
  "customers.restored": "ok",
  "customers.archived": "warn",
};

const text = (value: unknown): string => (typeof value === "string" ? value : "");

// fields are the fields a change names, in the words' order of them: "name, address and terms".
function fields(e: Entry): string {
  const named = Array.isArray(e.details.fields) ? e.details.fields.filter((f) => typeof f === "string") : [];
  const words = named.map((f) => (te(`customers.fields.${f}`) ? t(`customers.fields.${f}`) : f));
  return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(words);
}

// keypath is the words for the entry's action, or the words for one these words do not know yet.
function keypath(e: Entry): string {
  const action = e.action.startsWith("customers.") ? e.action.slice("customers.".length) : "";
  return action && te(`customers.entries.${action}`) ? `customers.entries.${action}` : "customers.entries.other";
}
</script>

<template>
  <ul class="bc-tl">
    <li v-for="e in entries" :key="e.id" :class="TONES[e.action]">
      <I18nT :keypath="keypath(e)" scope="global">
        <template #who>
          <template v-if="e.actor_kind === 'customer'">{{ e.actor_name }}</template>
          <b v-else>{{ e.actor_name }}</b>
        </template>
        <template #fields>{{ fields(e) }}</template>
        <template #note>{{ text(e.details.note) }}</template>
        <template #action>{{ e.action }}</template>
      </I18nT>
      <span class="when">{{ startSentence(dayAndTime(e.occurred_at)) }}</span>
    </li>
  </ul>
</template>
