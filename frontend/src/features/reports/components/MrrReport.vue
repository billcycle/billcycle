<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import BarsChart from "@/components/BarsChart.vue";
import KpiTile from "@/components/KpiTile.vue";
import LineChart from "@/components/LineChart.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Change, Recurring, Span } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { moneyChange, moneyWhole } from "@/utils/money";

// Monthly recurring, as drawn: what the subscriptions bring in each month, added up from each subscription's history,
// so that its figure is the Subscriptions page's and home's. The figures: monthly recurring at the end of the period,
// or today while it runs, from how many subscriptions and, while it runs, how many of them on autopay, which opens the
// subscriptions; what the period gained and what it lost, each from how many subscriptions, with those cancelled that
// still run, which count as lost once they end, and the last day they run to; and churn, what the period lost of what
// was recurring as it began. Then monthly recurring at the end of each month as a line, stopping at this month; what
// each month gained and lost as bars; each change, the oldest first, each opening its subscription; and each month as
// figures.
//
// Where the drawing lists the subscriptions that started, left and are ending, each once, this lists each change on
// the day it happened, so that a subscription paused and resumed, or changed in amount, says so; a pause says the day
// it began as well as its end, and every row opens its subscription, an ended one too.
const props = defineProps<{ report: Recurring }>();
const { t, locale } = useI18n();
const words = useReportWords();
const standing = useSubscriptionWords();
const router = useRouter();

const span = computed(() => props.report.period as Span);
const say = (minor: number): string => words.amount(minor, props.report.currency);
const change = (minor: number): string => moneyChange(minor, props.report.currency, locale.value);
const subscriptions = (n: number): string => t("reports.mrr.subscriptions", { n: words.count(n) }, n);
const day = (d: string): string => words.day(d, props.report.today);

const tiles = computed(() => {
  const r = props.report;
  const ending =
    r.ending > 0 && r.ends_by
      ? t("reports.mrr.ending", { n: words.count(r.ending), day: day(r.ends_by) }, r.ending)
      : "";
  const from = day(span.value.from);
  return [
    {
      label: t("reports.mrr.monthly"),
      value: say(r.monthly),
      sub:
        r.autopay === null
          ? subscriptions(r.subscriptions)
          : t("reports.mrr.onAutopay", { subscriptions: subscriptions(r.subscriptions), n: words.count(r.autopay) }),
      icon: "arrow-repeat",
      to: { name: "admin-subscriptions" },
    },
    {
      label: t("reports.mrr.new", { when: words.when(span.value.name) }),
      value: change(r.gained.amount),
      sub: subscriptions(r.gained.count),
      icon: "plus-circle",
    },
    {
      label: t("reports.mrr.lost"),
      value: change(-r.lost.amount),
      sub: ending
        ? t("reports.mrr.lostSub", { subscriptions: subscriptions(r.lost.count), ending })
        : subscriptions(r.lost.count),
      icon: "dash-circle",
    },
    {
      label: t("reports.mrr.churn"),
      value: r.churn === null ? t("reports.none") : words.tenths(r.churn),
      sub:
        r.base.amount > 0
          ? t("reports.mrr.churnSub", {
              amount: moneyWhole(r.base.amount, r.currency, locale.value),
              day: from,
              subscriptions: subscriptions(r.base.count),
            })
          : t("reports.mrr.noBase", { day: from }),
      icon: "graph-down-arrow",
    },
  ];
});

const labels = computed(() => props.report.months.map((m) => words.month(m.month)));

const what = (c: Change): string => words.happened(c, props.report.today);

const opening = (c: Change): RouteLocationRaw => ({
  name: "admin-subscription",
  params: { id: String(c.subscription) },
});

// A click anywhere on a row opens its subscription, but a click on the link in it is the link's own.
function open(c: Change, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(c));
  }
}
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-xl-7">
      <div class="card" data-test="mrr-chart">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.mrr.chart") }}</h2>
            <p class="bc-sub">{{ t("reports.mrr.chartSub", { period: words.periodName(span) }) }}</p>
          </div>
        </div>
        <div class="card-body">
          <LineChart
            :values="report.months.map((m) => m.monthly)"
            :labels="labels"
            :currency="report.currency"
            :label="t('reports.mrr.chartLabel', { period: words.periodName(span) })"
            :height="240"
          />
        </div>
      </div>
    </div>
    <div class="col-xl-5">
      <div class="card" data-test="moves">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.mrr.moves") }}</h2>
            <p class="bc-sub">{{ t("reports.mrr.movesSub") }}</p>
          </div>
        </div>
        <div class="card-body">
          <div class="bc-legend">
            <span><i style="--c: var(--bc-accent-track)"></i>{{ t("reports.mrr.lost") }}</span>
            <span><i style="--c: var(--bc-accent)"></i>{{ t("reports.mrr.gained") }}</span>
          </div>
          <div class="mt-2">
            <BarsChart
              :series="[
                { name: t('reports.mrr.lost'), values: report.months.map((m) => m.lost) },
                { name: t('reports.mrr.gained'), values: report.months.map((m) => m.gained) },
              ]"
              :labels="labels"
              :currency="report.currency"
              :label="t('reports.mrr.movesLabel', { period: words.periodName(span) })"
              :height="210"
            />
          </div>
        </div>
      </div>
    </div>
    <div class="col-xl-7">
      <div class="card" data-test="changes">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.mrr.changed") }}</h2>
            <p class="bc-sub">
              {{
                t(
                  "reports.mrr.changes",
                  { n: words.count(report.changes.length), when: words.when(span.name) },
                  report.changes.length,
                )
              }}
            </p>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.customer") }}</th>
                <th scope="col" class="d-none d-sm-table-cell">{{ t("reports.mrr.whatHappened") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.mrr.eachMonth") }}</th>
                <th scope="col">{{ t("reports.mrr.status") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="report.changes.length === 0">
                <td colspan="4" class="text-body-secondary">
                  {{ t("reports.mrr.nothing", { when: words.when(span.name) }) }}
                </td>
              </tr>
              <tr v-for="(c, i) in report.changes" :key="i" @click="open(c, $event)">
                <td>
                  <RouterLink :to="opening(c)" class="fw-semibold text-reset text-decoration-none">{{
                    c.customer
                  }}</RouterLink><span class="bc-cell-sub"
                    >{{ c.name }}<span class="d-sm-none"> · {{ what(c) }}</span></span
                  >
                </td>
                <td class="d-none d-sm-table-cell">{{ what(c) }}</td>
                <td class="bc-money">{{ change(c.amount) }}</td>
                <td>
                  <StatusBadge :tone="standing.tone(c.status)">{{ standing.status(c.status) }}</StatusBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    <div class="col-xl-5">
      <div class="card" data-test="by-month">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.mrr.byMonth") }}</h2>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 table-sm">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.month") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.mrr.recurring") }}</th>
                <th scope="col" class="bc-money d-none d-xxl-table-cell">{{ t("reports.mrr.subscriptionsHead") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.mrr.newHead") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.mrr.lostHead") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="m in report.months" :key="m.month">
                <td>{{ words.month(m.month) }}</td>
                <td class="bc-money">
                  <template v-if="m.monthly !== null">{{ say(m.monthly) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money d-none d-xxl-table-cell">
                  <template v-if="m.subscriptions !== null">{{ words.count(m.subscriptions) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money">
                  <template v-if="m.gained">{{ change(m.gained) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money">
                  <template v-if="m.lost">{{ change(-m.lost) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td>{{ words.whole(span.name) }}</td>
                <td class="bc-money">{{ say(report.monthly) }}</td>
                <td class="bc-money d-none d-xxl-table-cell">{{ words.count(report.subscriptions) }}</td>
                <td class="bc-money">
                  <template v-if="report.gained.amount">{{ change(report.gained.amount) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money">
                  <template v-if="report.lost.amount">{{ change(-report.lost.amount) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>
