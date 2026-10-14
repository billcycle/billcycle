<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useDayList } from "@/composables/useDayList";
import { useLoad } from "@/composables/useLoad";
import { getQuotes, quotePDF, type PortalQuote } from "@/features/portal-quotes/api";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useBusinessStore } from "@/stores/business";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";
import { calendarDay, dayAndYear, fromToday, longDay } from "@/utils/dates";

// The customer's quotes, as the drawing's portal-quotes has them: Waiting for you, the quotes sent to them that can
// still be approved, the soonest to run out first, each with what it is for, its number, when it was sent and until when
// it is valid, what it comes to once and then every month, the deposit approving it invoices (each figure left out
// when it is nothing, as drawn), Review, which opens it, and its PDF; and Earlier quotes, the rest, the last sent first, each opening its own page. How many wait is put in the
// side nav's count each time the page lists them.
//
// Under the quotes waiting, the drawing's footer names who can approve them: everybody whose role at the customer lets
// them, as People lists them; and, for an account owner, Change who, which opens People.
const { t } = useI18n();
const router = useRouter();
const words = useQuoteWords();
const business = useBusinessStore();
const waiting = usePortalQuotesStore();
const session = usePortalSessionStore();

const load = useLoad(async () => {
  const p = await getQuotes();
  waiting.count = p.waiting.length;
  return p;
});
onMounted(() => void load.load());
const page = computed(() => load.data.value);

const list = useDayList();
const approvers = computed(() => {
  const names = page.value?.approvers ?? [];
  return names.length > 0 && session.me
    ? t("portalQuotes.canApprove", { names: list(names), customer: session.me.customer.name })
    : "";
});

const sub = computed(() => {
  if (!business.facts) {
    return "";
  }
  return business.facts.name ? t("portalQuotes.sub", { business: business.facts.name }) : t("portalQuotes.subNoName");
});

const opening = (q: PortalQuote): RouteLocationRaw => ({ name: "portal-quote", params: { number: q.number } });

// A click anywhere on a row opens it, but a click on a link in it is the link's own.
function open(q: PortalQuote, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(q));
  }
}

// Under a waiting quote's title: "QUO-2026-0090 · sent Nov 30 · valid until December 30, 2026, in 3 weeks".
const about = (q: PortalQuote, today: string): string =>
  t("portalQuotes.about", {
    number: q.number,
    sent: calendarDay(q.sent_on),
    until: longDay(q.valid_until),
    when: fromToday(q.valid_until, today),
  });
</script>

<template>
  <PageHead :title="t('portalQuotes.title')" :sub="sub" />
  <div v-if="load.error.value && !page" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <div v-if="page" class="vstack gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>
            {{ t("portalQuotes.waiting") }}
            <span v-if="page.waiting.length > 0" class="badge rounded-pill text-bg-primary ms-1">{{
              page.waiting.length
            }}</span>
          </h2>
        </div>
      </div>
      <div v-if="page.waiting.length > 0" class="card-body">
        <div
          v-for="(q, i) in page.waiting"
          :key="q.number"
          class="d-flex flex-wrap align-items-start gap-3"
          :class="{ 'border-top pt-3 mt-3': i > 0 }"
          data-test="waiting"
        >
          <span class="bc-org d-none d-sm-inline-grid"><i class="bi bi-file-earmark-text" aria-hidden="true"></i></span>
          <div class="flex-grow-1 min-w-0">
            <div class="fw-semibold">{{ q.title || q.number }}</div>
            <div class="small text-body-secondary">{{ about(q, page.today) }}</div>
            <div v-if="q.total > 0 || q.monthly_total > 0 || q.deposit > 0" class="d-flex flex-wrap gap-4 mt-3">
              <div v-if="q.total > 0">
                <div class="bc-label">{{ t("portalQuotes.once") }}</div>
                <div class="fw-semibold bc-money">{{ words.amount(q.total, q.currency) }}</div>
              </div>
              <div v-if="q.monthly_total > 0">
                <div class="bc-label">{{ t("portalQuotes.monthly") }}</div>
                <div class="fw-semibold bc-money">{{ words.amount(q.monthly_total, q.currency) }}</div>
              </div>
              <div v-if="q.deposit > 0">
                <div class="bc-label">{{ t("portalQuotes.deposit", { percent: q.deposit_percent }) }}</div>
                <div class="fw-semibold bc-money">{{ words.amount(q.deposit, q.currency) }}</div>
              </div>
            </div>
          </div>
          <div class="d-flex flex-wrap gap-2">
            <RouterLink :to="opening(q)" class="btn btn-primary"
              >{{ t("portalQuotes.review") }}<span class="visually-hidden">{{ " " + q.number }}</span></RouterLink
            >
            <a :href="quotePDF(q.number)" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              ><i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalQuotes.pdf")
              }}<span class="visually-hidden">{{ " " + q.number }}</span></a
            >
          </div>
        </div>
      </div>
      <p v-else class="text-body-secondary m-0 p-3">{{ t("portalQuotes.noneWaiting") }}</p>
      <div v-if="page.waiting.length > 0 && approvers" class="card-footer bg-transparent">
        <span class="small text-body-secondary"
          ><i class="bi bi-people me-1" aria-hidden="true"></i>{{ approvers
          }}<template v-if="session.can('account')"
            >{{ " "
            }}<RouterLink :to="{ name: 'portal-people' }">{{ t("portalQuotes.changeWho") }}</RouterLink></template
          ></span
        >
      </div>
    </div>
    <div v-if="page.earlier.length > 0" class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalQuotes.earlier") }}</h2>
          <p class="bc-sub">{{ t("portalQuotes.earlierSub") }}</p>
        </div>
      </div>
      <div class="table-responsive">
        <table class="table table-hover align-middle mb-0 bc-rows-open">
          <thead>
            <tr>
              <th scope="col">{{ t("portalQuotes.quote") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("portal.for") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("portalQuotes.sent") }}</th>
              <th scope="col" class="bc-money">{{ t("portalQuotes.once") }}</th>
              <th scope="col">{{ t("portalQuotes.status") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="q in page.earlier" :key="q.number" @click="open(q, $event)">
              <td>
                <RouterLink :to="opening(q)" class="fw-semibold text-nowrap text-reset text-decoration-none">{{
                  q.number
                }}</RouterLink>
              </td>
              <td class="d-none d-md-table-cell">
                {{ q.title }}
                <span v-if="q.monthly_total > 0" class="bc-cell-sub">{{
                  t("portalQuotes.thenMonthly", { amount: words.amount(q.monthly_total, q.currency) })
                }}</span>
              </td>
              <td class="d-none d-md-table-cell">{{ dayAndYear(q.sent_on) }}</td>
              <td class="bc-money">{{ words.amount(q.total, q.currency) }}</td>
              <td>
                <StatusBadge :status="words.stamp(q.status)">{{ words.status(q.status) }}</StatusBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
