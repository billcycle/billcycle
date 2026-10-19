<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { chargedIcon, useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import type { Listed } from "@/features/subscriptions/api";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { calendarDay, fromToday, shortDay } from "@/utils/dates";

// A list of subscriptions, as the drawing's: who each bills; what it bills and how often; what each invoice bills
// before tax, and what for ("a month"); its next run, with how far off it is ("in 4 days"), or for a paused one that it
// comes when it resumes; autopay, chipped with the card or bank account it charges, Paused while it waits for another,
// or Emailed to pay; and where it stands. On a phone the list keeps the customer, the amount and the status, and the
// line under the customer names what it bills and when it runs next; Autopay shows on a wide screen. One with no run to
// come has a dash for its day. One its customer cancelled has no more runs and says the day it ends in their place, and
// under its badge that the customer cancelled it, and when. A row opens the subscription's page; the customer's name is
// the link to it, for the keyboard. One autopay is failing for, with an invoice it is retrying, chips the card in red
// and stands as Retrying, with the day of the next try under it.
const props = defineProps<{ subscriptions: Listed[]; empty: string; today: string }>();
const { t } = useI18n();
const words = useSubscriptionWords();
const autopay = useAutopayWords();
const router = useRouter();

const to = (s: Listed) => ({ name: "admin-subscription", params: { id: String(s.id) } });

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(s: Listed, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push(to(s));
  }
}

// cancelled is the cancellation of one its customer cancelled that is yet to end.
const cancelled = (s: Listed) => (standing(s) === "cancelled" ? s.cancelled : null);

// What the phone's line under the customer says: what it bills, and when next, or when a cancelled one ends.
function phoneLine(s: Listed): string {
  const c = cancelled(s);
  if (c) {
    return t("subscriptions.endsOn", { name: s.name, day: calendarDay(c.ends_on) });
  }
  return s.next_run_on ? t("subscriptions.nextOn", { name: s.name, day: calendarDay(s.next_run_on) }) : s.name;
}
const soon = (s: Listed): string =>
  s.status === "paused" ? t("subscriptions.whenResumes") : s.next_run_on ? fromToday(s.next_run_on, props.today) : "";
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("subscriptions.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("subscriptions.bills") }}</th>
          <th scope="col" class="bc-money">{{ t("subscriptions.amount") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("subscriptions.nextRunColumn") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("subscriptions.autopay") }}</th>
          <th scope="col">{{ t("subscriptions.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in subscriptions" :key="s.id" @click="open(s, $event)">
          <td>
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="s.customer.name" />
              <span class="min-w-0">
                <RouterLink :to="to(s)" class="fw-semibold text-reset text-decoration-none">{{
                  s.customer.name
                }}</RouterLink>
                <span class="bc-cell-sub d-md-none">{{ phoneLine(s) }}</span>
              </span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="fw-semibold">{{ s.name }}</span>
            <span class="bc-cell-sub">{{ words.every(s) }}</span>
          </td>
          <td class="bc-money">
            {{ words.amount(s.amount, s.currency) }}<span class="bc-cell-sub">{{ words.per(s) }}</span>
          </td>
          <td class="d-none d-md-table-cell">
            <template v-if="cancelled(s)">
              <span class="text-body-secondary">{{ t("subscriptions.noMoreRuns") }}</span>
              <span class="bc-cell-sub">{{
                t("subscriptions.itEnds", { day: calendarDay(cancelled(s)!.ends_on) })
              }}</span>
            </template>
            <template v-else-if="s.next_run_on">
              <span class="bc-num">{{ calendarDay(s.next_run_on) }}</span>
              <span class="bc-cell-sub">{{ soon(s) }}</span>
            </template>
            <span v-else class="text-body-secondary">{{ t("subscriptions.nothing") }}</span>
          </td>
          <td class="d-none d-lg-table-cell" data-test="autopay">
            <BaseChip
              v-if="s.charges?.method"
              :tone="s.retrying ? 'danger' : 'success'"
              :icon="chargedIcon(s.charges.method)"
              >{{ autopay.method(s.charges.method) }}</BaseChip
            >
            <BaseChip v-else-if="s.charges" tone="warning" icon="pause-circle">{{
              t("subscriptions.autopayPaused")
            }}</BaseChip>
            <span v-else class="text-body-secondary">{{ t("subscriptions.emailedToPay") }}</span>
          </td>
          <td v-if="s.retrying" data-test="retrying">
            <StatusBadge tone="warn">{{ t("autopayTries.retrying") }}</StatusBadge>
            <span class="bc-cell-sub text-danger">{{
              t("autopayTries.nextTry", { day: calendarDay(s.retrying.next) })
            }}</span>
          </td>
          <td v-else>
            <StatusBadge :tone="words.tone(standing(s))">{{ words.status(standing(s)) }}</StatusBadge>
            <span v-if="cancelled(s)" class="bc-cell-sub">{{
              t("subscriptions.byCustomer", { day: shortDay(cancelled(s)!.at) })
            }}</span>
          </td>
        </tr>
        <tr v-if="subscriptions.length === 0">
          <td colspan="6" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
