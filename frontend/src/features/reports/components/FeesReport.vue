<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BarsChart from "@/components/BarsChart.vue";
import KpiTile from "@/components/KpiTile.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { Fees, Span, Way } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useWayWords } from "@/features/reports/composables/useWayWords";
import { feeWays } from "@/features/reports/feeWays";
import { inRow, sentences } from "@/utils/lists";

// Fees collected, as drawn: the processing fees customers paid over the period against what the payment providers
// kept of their payments; by month, as bars and as figures; and by provider, each way it takes payments with what
// customers pay on it now. A payment whose fee its provider has yet to say counts for nothing kept, as the Payments
// list counts it, and the tile says how many there are. What the providers kept besides for disputes is no part of
// their fees, which the fees customers pay are set to cover, so the tile says it apart. Under the table, in place of
// the drawing's providers' price lists, which BillCycle does not keep, is what each provider kept, and for disputes,
// then what customers pay now and where it is set.
const props = defineProps<{ report: Fees }>();
const { t, locale } = useI18n();
const words = useReportWords();
const ways = useWayWords();
const payments = usePaymentWords();

const rows = computed<Way[]>(() => feeWays(props.report));

const span = computed(() => props.report.period as Span);
const say = (minor: number): string => words.amount(minor, props.report.currency);
const list = (parts: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(parts);

const pays = (w: Way): string => ways.paysOn(w, props.report.terms, props.report.currency);
const what = (w: Way): string =>
  w.method === "paypal" ? t("reports.fees.everyPayment") : payments.methodName(w.method);

const tiles = computed(() => {
  const r = props.report;
  const terms = r.terms;
  const charged = [
    terms.card.on
      ? t("reports.fees.onCards", {
          provider: ways.provider(terms.card_provider),
          terms: ways.pays(terms.card, r.currency),
        })
      : "",
    terms.paypal && terms.paypal_fee.on
      ? t("reports.fees.onPayPal", {
          provider: ways.provider(terms.paypal_provider),
          terms: ways.pays(terms.paypal_fee, r.currency),
        })
      : "",
  ].filter(Boolean);
  const providers = [...new Set(rows.value.map((w) => ways.provider(w.provider)))];
  // On the ways a fee can be charged on, cards and PayPal, what customers paid against what the providers kept.
  const chargeable = r.ways.filter((w) => w.method === "card" || w.method === "paypal");
  const covered = chargeable.reduce((s, w) => s + w.fees, 0);
  const cost = chargeable.reduce((s, w) => s + w.kept, 0);
  return [
    {
      label: t("reports.feesCollected"),
      value: say(r.fees),
      sub: charged.length > 0 ? inRow(charged) : t("reports.fees.noneCharged"),
      icon: "credit-card",
    },
    {
      label: t("reports.fees.providersFees"),
      value: say(r.kept),
      sub: t("reports.fees.keptBy", { providers: list(providers) }),
      icon: "lightning-charge",
      extra: [
        r.not_known > 0 ? t("reports.fees.notKnown", { n: words.count(r.not_known) }, r.not_known) : "",
        r.disputes > 0 ? t("reports.fees.forDisputes", { amount: say(r.disputes) }) : "",
      ].filter(Boolean),
    },
    {
      label: t("reports.fees.notCovered"),
      value: say(r.kept - r.fees),
      sub: t("reports.fees.notCoveredSub"),
      icon: "dash-circle",
    },
    {
      label: t("reports.fees.covered"),
      value: words.share(covered, cost),
      sub: t("reports.fees.coveredSub"),
      icon: "check2-circle",
    },
  ];
});

const labels = computed(() => props.report.months.map((m) => words.month(m.month)));
const keptLine = computed(() => ways.keptLine(props.report.ways));
// What customers pay now on each way, as the line under the table says it.
const customersPay = computed(() => {
  const terms = props.report.terms;
  const currency = props.report.currency;
  const parts = [
    terms.card.on
      ? t("reports.fees.payOnCards", { terms: ways.pays(terms.card, currency) })
      : t("reports.fees.payNothingOnCards"),
  ];
  if (terms.paypal) {
    parts.push(
      terms.paypal_fee.on
        ? t("reports.fees.payWithPayPal", { terms: ways.pays(terms.paypal_fee, currency) })
        : t("reports.fees.payNothingWithPayPal"),
    );
  }
  parts.push(t("reports.fees.payNothingFromBank"));
  return list(parts);
});
// The line under the table: what each provider kept, when any has said, and for disputes, when any did, then what
// customers pay now.
const footLine = computed(() =>
  sentences([
    keptLine.value ? t("reports.methods.keptBefore", { kept: keptLine.value }) : "",
    ways.disputesLine(rows.value, props.report.currency),
    t("reports.fees.customersPayLine", { parts: customersPay.value }),
  ]),
);
const difference = (w: Way): number => w.fees - w.kept;
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-xl-8">
      <div class="vstack gap-4">
        <div class="card" data-test="fees-chart">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("reports.fees.byMonth") }}</h2>
              <p class="bc-sub">{{ words.soFar(span, report.today) }}</p>
            </div>
          </div>
          <div class="card-body">
            <div class="bc-legend">
              <span><i style="--c: var(--bc-accent-track)"></i>{{ t("reports.fees.providersFees") }}</span>
              <span><i style="--c: var(--bc-accent)"></i>{{ t("reports.feesCollected") }}</span>
            </div>
            <div class="mt-2">
              <BarsChart
                :series="[
                  { name: t('reports.fees.providersFees'), values: report.months.map((m) => m.kept) },
                  { name: t('reports.feesCollected'), values: report.months.map((m) => m.fees) },
                ]"
                :labels="labels"
                :currency="report.currency"
                :label="t('reports.fees.chartLabel', { period: words.periodName(span) })"
                :height="240"
              />
            </div>
          </div>
        </div>
        <div class="card" data-test="by-provider">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("reports.fees.byProvider") }}</h2>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("reports.fees.provider") }}</th>
                  <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.methods.payments") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("reports.fees.customersPay") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.feesCollected") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.providersFees") }}</th>
                  <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.fees.difference") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="w in rows" :key="`${w.method}-${w.provider}`">
                  <td>
                    <span class="fw-semibold">{{ ways.provider(w.provider) }}</span><span class="bc-cell-sub"
                      >{{ what(w) }}<span class="d-md-none"> · {{ pays(w) }}</span></span
                    >
                  </td>
                  <td class="bc-money d-none d-sm-table-cell">{{ words.count(w.payments) }}</td>
                  <td class="bc-whole d-none d-md-table-cell">{{ pays(w) }}</td>
                  <td class="bc-money">
                    <template v-if="w.fees">{{ say(w.fees) }}</template>
                    <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                  </td>
                  <td class="bc-money">{{ say(w.kept) }}</td>
                  <td class="bc-money d-none d-sm-table-cell">
                    <template v-if="difference(w)">{{ say(difference(w)) }}</template>
                    <span v-else class="text-body-secondary">{{ say(0) }}</span>
                  </td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ t("reports.total") }}</td>
                  <td class="bc-money d-none d-sm-table-cell">
                    {{ words.count(rows.reduce((s, w) => s + w.payments, 0)) }}
                  </td>
                  <td class="d-none d-md-table-cell"></td>
                  <td class="bc-money">{{ say(report.fees) }}</td>
                  <td class="bc-money">{{ say(report.kept) }}</td>
                  <td class="bc-money d-none d-sm-table-cell">{{ say(report.fees - report.kept) }}</td>
                </tr>
              </tfoot>
            </table>
          </div>
          <div class="card-footer bg-transparent">
            <p class="small text-body-secondary mb-0">
              {{ footLine }}
              <RouterLink :to="{ name: 'admin-settings-payments' }">{{ t("reports.fees.settings") }}</RouterLink>
              {{ t("reports.fees.settingsSets") }}
            </p>
          </div>
        </div>
      </div>
    </div>
    <div class="col-xl-4">
      <div class="card" data-test="fee-figures">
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
                <th scope="col" class="bc-money">{{ t("reports.feesCollected") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.fees.providersFees") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="m in report.months" :key="m.month">
                <td class="bc-whole">{{ words.month(m.month) }}</td>
                <td class="bc-money">{{ say(m.fees) }}</td>
                <td class="bc-money">{{ say(m.kept) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td>{{ words.whole(span.name) }}</td>
                <td class="bc-money">{{ say(report.fees) }}</td>
                <td class="bc-money">{{ say(report.kept) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>
