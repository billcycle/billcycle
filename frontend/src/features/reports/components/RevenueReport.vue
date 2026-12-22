<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import BarsChart from "@/components/BarsChart.vue";
import KpiTile from "@/components/KpiTile.vue";
import OrgTile from "@/components/OrgTile.vue";
import type { Revenue, Span } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";

// Revenue, as drawn: what was billed and collected over the period, as admin's home adds them up; what share of it was
// collected, with what is still open on the period's invoices; the days invoices took to be paid, autopay's left out,
// or a dash while none was paid; each month as bars and as figures; and the customers billed the most, eight at most,
// each with their share of the first's as a bar and of all that was billed as a figure, and what they owe now. A row
// opens its customer.
const props = defineProps<{ report: Revenue }>();
const { t } = useI18n();
const words = useReportWords();
const router = useRouter();

const span = computed(() => props.report.period as Span);
const say = (minor: number): string => words.amount(minor, props.report.currency);

const tiles = computed(() => {
  const r = props.report;
  return [
    {
      label: t("reports.revenue.billed"),
      value: say(r.billed.amount),
      sub: t("reports.invoices", { n: words.count(r.billed.count) }, r.billed.count),
      icon: "receipt",
      to: { name: "admin-invoices" },
    },
    {
      label: t("reports.revenue.collected"),
      value: say(r.collected.amount),
      sub: t("reports.payments", { n: words.count(r.collected.count) }, r.collected.count),
      icon: "cash-coin",
      to: { name: "admin-payments" },
    },
    {
      label: t("reports.revenue.ofBilled"),
      value: words.share(r.collected.amount, r.billed.amount),
      sub: t("reports.revenue.stillOpen", { amount: say(r.open) }),
      icon: "pie-chart",
    },
    {
      label: t("reports.revenue.daysToPay"),
      value: r.days_to_pay === null ? t("reports.none") : words.days(r.days_to_pay),
      sub: t("reports.revenue.daysToPaySub"),
      icon: "hourglass-split",
    },
  ];
});

const labels = computed(() => props.report.months.map((m) => words.month(m.month)));
const widest = computed(() => props.report.top[0]?.billed ?? 0);
const opening = (slug: string): RouteLocationRaw => ({ name: "admin-customer", params: { slug } });

// A click anywhere on a row opens its customer, but a click on the link in it is the link's own.
function open(slug: string, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(slug));
  }
}
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-12">
      <div class="card" data-test="billed-chart">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.revenue.chart") }}</h2>
            <p class="bc-sub">{{ words.byMonth(span, report.today) }}</p>
          </div>
        </div>
        <div class="card-body">
          <div class="bc-legend">
            <span><i style="--c: var(--bc-accent-track)"></i>{{ t("reports.revenue.billed") }}</span>
            <span><i style="--c: var(--bc-accent)"></i>{{ t("reports.revenue.collected") }}</span>
          </div>
          <div class="mt-2">
            <BarsChart
              :series="[
                { name: t('reports.revenue.billed'), values: report.months.map((m) => m.billed) },
                { name: t('reports.revenue.collected'), values: report.months.map((m) => m.collected) },
              ]"
              :labels="labels"
              :currency="report.currency"
              :label="t('reports.revenue.chartLabel', { period: words.periodName(span) })"
              :height="260"
            />
          </div>
        </div>
      </div>
    </div>
    <div class="col-xl-8">
      <div class="card h-100" data-test="top">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.revenue.top") }}</h2>
            <p class="bc-sub">{{ t("reports.revenue.topSub", { when: words.when(span.name) }) }}</p>
          </div>
          <div class="bc-acts">
            <RouterLink :to="{ name: 'admin-customers' }" class="btn btn-outline-secondary btn-sm">
              {{ t("reports.revenue.allCustomers") }}
            </RouterLink>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.customer") }}</th>
                <th scope="col" class="bc-money d-none d-xxl-table-cell">{{ t("reports.invoicesHead") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.revenue.billed") }}</th>
                <th scope="col" class="d-none d-sm-table-cell">{{ t("reports.share") }}</th>
                <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.revenue.openNow") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="report.top.length === 0">
                <td colspan="5" class="text-body-secondary">
                  {{ t("reports.revenue.nothing", { when: words.when(span.name) }) }}
                </td>
              </tr>
              <tr v-for="c in report.top" :key="c.slug" @click="open(c.slug, $event)">
                <td>
                  <span class="d-inline-flex align-items-center gap-2">
                    <OrgTile :name="c.name" />
                    <RouterLink :to="opening(c.slug)" class="min-w-0 text-reset text-decoration-none">{{
                      c.name
                    }}</RouterLink>
                  </span>
                </td>
                <td class="bc-money d-none d-xxl-table-cell">{{ words.count(c.invoices) }}</td>
                <td class="bc-money">{{ say(c.billed) }}</td>
                <td class="d-none d-sm-table-cell">
                  <div class="d-flex align-items-center gap-2">
                    <div class="bc-work-meter flex-grow-1">
                      <div
                        class="progress"
                        role="progressbar"
                        :aria-label="t('reports.revenue.shareLabel')"
                        :aria-valuenow="Math.round(widest ? (c.billed / widest) * 100 : 0)"
                        aria-valuemin="0"
                        aria-valuemax="100"
                        style="height: 6px"
                      >
                        <div
                          class="progress-bar"
                          :style="{ width: `${Math.min(100, widest ? (c.billed / widest) * 100 : 0)}%` }"
                        ></div>
                      </div>
                    </div>
                    <span class="bc-num small">{{ words.share(c.billed, report.billed.amount) }}</span>
                  </div>
                </td>
                <td class="bc-money d-none d-md-table-cell">
                  <template v-if="c.open">{{ say(c.open) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    <div class="col-xl-4">
      <div class="card h-100" data-test="figures">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.figures") }}</h2>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 table-sm">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.month") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.revenue.billed") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.revenue.collected") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="m in report.months" :key="m.month">
                <td class="bc-whole">{{ words.month(m.month) }}</td>
                <td class="bc-money">{{ say(m.billed) }}</td>
                <td class="bc-money">{{ say(m.collected) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td class="bc-whole">{{ words.whole(span.name) }}</td>
                <td class="bc-money">{{ say(report.billed.amount) }}</td>
                <td class="bc-money">{{ say(report.collected.amount) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>
