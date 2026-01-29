<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { I18nT } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import type { Entry } from "@/features/activity/api";
import ActorPicture from "@/features/activity/components/ActorPicture.vue";
import { useEntryWords } from "@/features/activity/composables/useEntryWords";
import { dayHeading, localDay, timeOfDay } from "@/utils/dates";

// The trail, the newest first, under a heading for each day: each entry's time, who acted, by their picture and their
// name in bold, what they did, the quiet line under it, and the chip of the area it is in, which a phone leaves off.
//
// Each entry leads to what it is about, a customer's page, or opens beside the list by its address (?entry=), so that
// Back closes it. A click anywhere on an entry follows it; what was done is the link, for the keyboard. An entry is
// shaded under the pointer, as a table's rows that open are, and keeps the body's colour, as the drawing has it.
const props = defineProps<{ entries: Entry[] }>();
const words = useEntryWords();
const route = useRoute();
const router = useRouter();

interface Shown {
  entry: Entry;
  time: string;
  what: string;
  detail: string;
  area: string;
  to: RouteLocationRaw;
}

// Each day the entries fall on in the browser's zone, with its entries in the order they came.
const days = computed(() => {
  const out: { day: string; heading: string; entries: Shown[] }[] = [];
  for (const e of props.entries) {
    const day = localDay(e.occurred_at);
    const shown: Shown = {
      entry: e,
      time: timeOfDay(e.occurred_at),
      what: words.what(e),
      detail: words.detail(e),
      area: words.area(e.area),
      to: words.target(e) ?? { query: { ...route.query, entry: String(e.id) } },
    };
    const last = out.at(-1);
    if (last?.day === day) {
      last.entries.push(shown);
    } else {
      out.push({ day, heading: dayHeading(e.occurred_at), entries: [shown] });
    }
  }
  return out;
});

// A click anywhere on an entry follows it, but a click on the link in it is the link's own.
function open(s: Shown, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(s.to);
  }
}
</script>

<template>
  <div class="list-group list-group-flush bc-rows-open">
    <template v-for="d in days" :key="d.day">
      <div class="list-group-item bg-body-tertiary small fw-semibold text-body-secondary py-2">{{ d.heading }}</div>
      <div
        v-for="s in d.entries"
        :key="s.entry.id"
        class="list-group-item list-group-item-action text-body d-flex align-items-start gap-3 py-3"
        @click="open(s, $event)"
      >
        <span class="bc-work-time small text-body-secondary bc-num pt-1">{{ s.time }}</span>
        <ActorPicture :entry="s.entry" />
        <div class="flex-grow-1 min-w-0">
          <div>
            <I18nT keypath="activity.line" scope="global">
              <template #who>
                <b>{{ s.entry.actor_name }}</b>
              </template>
              <template #what>
                <RouterLink :to="s.to" class="text-reset text-decoration-none">{{ s.what }}</RouterLink>
              </template>
            </I18nT>
          </div>
          <div v-if="s.detail" class="small text-body-secondary text-break">{{ s.detail }}</div>
        </div>
        <span class="d-none d-sm-inline">
          <BaseChip>{{ s.area }}</BaseChip>
        </span>
      </div>
    </template>
  </div>
</template>
