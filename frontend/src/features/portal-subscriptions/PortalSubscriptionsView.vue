<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { getAutopay } from "@/features/portal-autopay/api";
import { useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import { getSubscriptions, type PortalSubscription } from "@/features/portal-subscriptions/api";
import { usePortalSubscriptionWords } from "@/features/portal-subscriptions/composables/usePortalSubscriptionWords";
import { standing } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore } from "@/stores/business";
import { fromToday, longDay } from "@/utils/dates";

// The customer's subscriptions in the portal, as the drawing's portal-subscriptions has them in layout B: a card for
// each, with its name and where it stands, what it bills before tax and how often, and Manage, which opens its page;
// then under a rule, the day of its next invoice with what that will come to, tax in, and how far off it is; Autopay,
// on with the method it charges, off, or paused for want of one (not drawn), which an ended one has no need of, and
// off for one staff took off autopay, as its invoices are emailed to pay; and
// what its invoices issued this year have paid. Those that bill come first, then any paused, then those that ended,
// which have no more invoices to come. One whose runs wait (its customer paying in another currency now) has none for
// now. One the customer cancelled is badged so, and has no more invoices, by the day it ends, nor autopay to pay it.
//
// What waits on later work is left out: "all by autopay" under what was paid, which the charges autopay makes will
// count; the line about a quote waiting for an answer that would change the amount (quotes); and How autopay works,
// whose email before each charge and retries come with those charges. A customer billed on no schedule is told it
// shows here when they are.
const { t } = useI18n();
const words = usePortalSubscriptionWords();
const business = useBusinessStore();

// The page reads the subscriptions and autopay together.
const load = useLoad(async () => {
  const [list, autopay] = await Promise.all([getSubscriptions(), getAutopay()]);
  return { ...list, autopay };
});
onMounted(load.load);
const list = computed(() => load.data.value);
const autopayWords = useAutopayWords();

// off is the Autopay column of a subscription autopay does not pay.
const off = computed(() => ({
  icon: "bi-dash-circle text-body-secondary",
  said: t("portalSubscriptions.autopayOff"),
  sub: t("portalSubscriptions.autopayOffSub"),
}));
// autopay is the Autopay column: on, with the method it charges, off, or paused for want of one; autopayOf is a
// subscription's, which is off while it does not charge itself.
const autopay = computed(() => {
  const a = list.value?.autopay;
  if (a?.status === "on" && a.method) {
    return {
      icon: "bi-check-circle-fill text-success",
      said: t("portalSubscriptions.autopayOn"),
      sub: autopayWords.method(a.method),
    };
  }
  if (a?.status === "paused") {
    return {
      icon: "bi-exclamation-triangle-fill text-warning",
      said: t("portalSubscriptions.autopayPaused"),
      sub: t("portalSubscriptions.autopayPausedSub"),
    };
  }
  return off.value;
});
const autopayOf = (s: PortalSubscription) => (s.charge_itself ? autopay.value : off.value);

// nextAmount is what the next invoice comes to, and how far off it is: "$950.00, in 3 weeks".
const nextAmount = (s: PortalSubscription): string =>
  t("portalSubscriptions.nextAmount", {
    amount: words.amount(s.next!.total, s.currency),
    when: fromToday(s.next!.on, list.value!.today),
  });

const noNext = (s: PortalSubscription): string =>
  s.status === "ended" ? t("portalSubscriptions.noMore") : t("portalSubscriptions.noneForNow");
</script>

<template>
  <PageHead :title="t('portalSubscriptions.title')" :sub="list ? words.sub(list.subscriptions) : ''" />
  <div v-if="load.error.value && !list" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="list">
    <div v-if="list.subscriptions.length > 0" class="vstack gap-4">
      <div v-for="s in list.subscriptions" :key="s.id" class="card" data-test="subscription">
        <div class="card-body">
          <div class="d-flex flex-wrap align-items-start gap-3">
            <span class="bc-org lg d-none d-sm-inline-grid" aria-hidden="true"><i class="bi bi-arrow-repeat"></i></span>
            <div class="flex-grow-1 min-w-0">
              <div class="d-flex flex-wrap align-items-center gap-2">
                <h2 class="h3 mb-0">{{ s.name }}</h2>
                <StatusBadge :tone="words.tone(standing(s))">{{ words.status(standing(s)) }}</StatusBadge>
              </div>
              <div class="text-body-secondary mt-1">{{ words.line(s) }}</div>
            </div>
            <RouterLink :to="{ name: 'portal-subscription', params: { id: s.id } }" class="btn btn-primary"
              >{{ t("portalSubscriptions.manage") }}<span class="visually-hidden">{{ " " + s.name }}</span></RouterLink
            >
          </div>
          <div class="border-top mt-3 pt-3">
            <div class="row g-3">
              <div class="col-sm-4" data-test="next">
                <div class="bc-label">{{ words.nextTitle(s) }}</div>
                <template v-if="s.cancelled && s.status !== 'ended'">
                  <div class="fw-semibold">{{ t("portalSubscriptions.noMore") }}</div>
                  <div class="small text-body-secondary">
                    {{ t("portalSubscriptions.endsOn", { day: longDay(s.cancelled.ends_on) }) }}
                  </div>
                </template>
                <template v-else-if="s.next">
                  <div class="fw-semibold">{{ longDay(s.next.on) }}</div>
                  <div class="small text-body-secondary">{{ nextAmount(s) }}</div>
                </template>
                <div v-else class="fw-semibold">{{ noNext(s) }}</div>
              </div>
              <div v-if="standing(s) !== 'ended' && standing(s) !== 'cancelled'" class="col-sm-4" data-test="autopay">
                <div class="bc-label">{{ t("portalSubscriptions.autopay") }}</div>
                <div class="fw-semibold d-flex align-items-center gap-1">
                  <i class="bi" :class="autopayOf(s).icon" aria-hidden="true"></i>{{ autopayOf(s).said }}
                </div>
                <div class="small text-body-secondary">{{ autopayOf(s).sub }}</div>
              </div>
              <div class="col-sm-4" data-test="paid">
                <div class="bc-label">{{ t("portalSubscriptions.paidThisYear") }}</div>
                <div class="fw-semibold">{{ words.amount(s.paid.total, s.currency) }}</div>
                <div class="small text-body-secondary">
                  {{ t("portalSubscriptions.paidCount", { n: s.paid.count }, s.paid.count) }}
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
    <div v-else class="card">
      <div class="card-body">
        <EmptyState :title="t('portalSubscriptions.none')" :level="2">
          {{
            business.facts?.name
              ? t("portalSubscriptions.noneBody", { business: business.facts.name })
              : t("portalSubscriptions.noneBodyNoName")
          }}
        </EmptyState>
      </div>
    </div>
  </template>
</template>
