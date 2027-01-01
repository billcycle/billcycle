<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import type { PaymentEvent } from "@/features/payment-events/api";
import EventStatus from "@/features/payment-events/components/EventStatus.vue";
import { useEventWords } from "@/features/payment-events/composables/useEventWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime, relativeDay } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// A list of payment events, the latest first: when each came, the provider it came from, its name as the provider
// writes it over what it means in plain words, whose it is and what it is about, and where it stands. Each row opens the
// event beside the list, at its own address, so that Back closes it; its name is the link to it, for the keyboard. The
// drawing opens only the failed row; every row opens here, as each has a panel worth reading. On a phone the provider
// and the time move under the name, and what it is about goes.
//
// An event that ran out of tries, which nobody has dealt with, has Replay under its status, for a role that may, which
// the page answers (replay) while it waits (busy, the event being replayed). One replayed says when, and one marked
// handled says so.
defineProps<{ events: PaymentEvent[]; empty: string; busy?: string }>();
const emit = defineEmits<{ replay: [event: PaymentEvent] }>();
const { t } = useI18n();
const words = useEventWords();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();

const when = (e: PaymentEvent): string => startSentence(dayAndTime(e.received_at));
const opening = (e: PaymentEvent): RouteLocationRaw => ({
  name: "admin-payment-events",
  params: { event: e.event },
  query: route.query,
});
// A provider's name breaks after each dot and underscore, so that a long one wraps in its column rather than widening
// it.
const parts = (type: string): string[] => type.split(/(?<=[._])/);

// A click anywhere on a row opens it, but a click on a link or a button in it is that one's own.
function open(e: PaymentEvent, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(e));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col" class="d-none d-sm-table-cell">{{ t("paymentEvents.whenColumn") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("paymentEvents.from") }}</th>
          <th scope="col">{{ t("paymentEvents.event") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("paymentEvents.about") }}</th>
          <th scope="col">{{ t("paymentEvents.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="e in events" :key="`${e.provider}-${e.event}`" @click="open(e, $event)">
          <td class="d-none d-sm-table-cell">
            <span class="bc-num text-nowrap">{{ when(e) }}</span>
          </td>
          <td class="d-none d-md-table-cell">
            <BaseChip :icon="words.icon(e.provider)">{{ words.provider(e.provider) }}</BaseChip>
          </td>
          <td>
            <RouterLink :to="opening(e)" class="fw-semibold text-reset text-decoration-none"
              ><span class="bc-mono"
                ><template v-for="(part, i) in parts(e.type)" :key="i">{{ part }}<wbr /></template></span
            ></RouterLink>
            <span class="bc-cell-sub"
              >{{ words.says(e)
              }}<template v-if="e.status === 'ignored'"
                ><template v-if="words.says(e)"> · </template>{{ t("paymentEvents.notUsed") }}</template
              ><span class="d-md-none"> · {{ words.provider(e.provider) }}</span
              ><span class="d-sm-none"> · {{ when(e) }}</span></span
            >
          </td>
          <td class="d-none d-lg-table-cell">{{ words.about(e) }}</td>
          <td>
            <EventStatus :status="e.status" />
            <div v-if="e.replayable && session.can('records.resend')" class="mt-2">
              <button
                type="button"
                class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
                :disabled="busy === e.event"
                @click="emit('replay', e)"
              >
                <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ t("paymentEvents.replay") }}
              </button>
            </div>
            <span v-else-if="e.handled" class="bc-cell-sub text-nowrap">{{ t("paymentEvents.handled") }}</span>
            <span v-else-if="e.replayed_at" class="bc-cell-sub text-nowrap">{{
              t("paymentEvents.replayedOn", { day: relativeDay(e.replayed_at) })
            }}</span>
          </td>
        </tr>
        <tr v-if="events.length === 0">
          <td colspan="5" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
