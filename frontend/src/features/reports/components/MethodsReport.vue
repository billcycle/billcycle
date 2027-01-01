<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import HBars from "@/components/HBars.vue";
import KpiTile from "@/components/KpiTile.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { Methods, Span } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useWayWords } from "@/features/reports/composables/useWayWords";
import { sentences } from "@/utils/lists";

// By method, as drawn: what came in over the period, as Revenue's Collected counts it; what of it came online, what
// autopay charged and what staff recorded; each method as a bar, card payments by brand; and each way money came, a
// method through its provider or recorded by staff, with its share, autopay's part, the fees customers paid on top and
// what the provider kept. Under the table, what each provider kept of what was paid through it before the fee, as a
// share, of the payments whose fee it has said, and what each kept besides for disputes, which the drawing has no
// words for, said as what it kept is.
const props = defineProps<{ report: Methods }>();
const { t } = useI18n();
const words = useReportWords();
const payments = usePaymentWords();
const ways = useWayWords();

const span = computed(() => props.report.period as Span);
const say = (minor: number): string => words.amount(minor, props.report.currency);

const tiles = computed(() => {
  const r = props.report;
  return [
    {
      label: t("reports.methods.collected"),
      value: say(r.collected.amount),
      sub: t("reports.payments", { n: words.count(r.collected.count) }, r.collected.count),
      icon: "cash-coin",
      to: { name: "admin-payments" },
    },
    {
      label: t("reports.methods.online"),
      value: say(r.online),
      sub: t("reports.methods.onlineSub", { share: words.share(r.online, r.collected.amount) }),
      icon: "globe",
    },
    {
      label: t("reports.methods.autopay"),
      value: say(r.autopay.amount),
      sub: t("reports.payments", { n: words.count(r.autopay.count) }, r.autopay.count),
      icon: "arrow-repeat",
    },
    {
      label: t("reports.methods.byStaff"),
      value: say(r.by_staff),
      sub: t("reports.methods.byStaffSub"),
      icon: "pencil",
    },
  ];
});

// What came by each method, through whichever provider, the most first.
const byMethod = computed(() => {
  const sums = new Map<string, number>();
  for (const w of props.report.ways) {
    sums.set(w.method, (sums.get(w.method) ?? 0) + w.amount);
  }
  return [...sums]
    .sort((a, b) => b[1] - a[1])
    .map(([method, amount]) => ({
      label: payments.methodName(method),
      value: amount,
      shown: say(amount),
      icon: payments.icon(method),
    }));
});

const cards = computed(() => {
  const paid = props.report.ways.filter((w) => w.method === "card");
  return { amount: paid.reduce((s, w) => s + w.amount, 0), count: paid.reduce((s, w) => s + w.payments, 0) };
});
const brands = computed(() =>
  props.report.brands.map((b) => ({ label: ways.brand(b.brand), value: b.amount, shown: say(b.amount) })),
);

const autopay = computed(() => props.report.ways.reduce((s, w) => s + w.autopay, 0));
const fees = computed(() => props.report.ways.reduce((s, w) => s + w.fees, 0));
const kept = computed(() => props.report.ways.reduce((s, w) => s + w.kept, 0));
const keptLine = computed(() => ways.keptLine(props.report.ways));
// The line under the table: what each provider kept, when any has said, and for disputes, when any did.
const footLine = computed(() =>
  sentences([
    keptLine.value ? t("reports.methods.keptBefore", { kept: keptLine.value }) : "",
    ways.disputesLine(props.report.ways, props.report.currency),
  ]),
);
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-xl-7">
      <div class="card" data-test="how-paid">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.methods.howPaid") }}</h2>
            <p class="bc-sub">{{ t("reports.methods.howPaidSub", { when: words.when(span.name) }) }}</p>
          </div>
        </div>
        <div class="card-body">
          <HBars v-if="byMethod.length > 0" :rows="byMethod" />
          <p v-else class="text-body-secondary mb-0">
            {{ t("reports.methods.nothing", { when: words.when(span.name) }) }}
          </p>
        </div>
      </div>
    </div>
    <div class="col-xl-5">
      <div class="card" data-test="brands">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.methods.brands") }}</h2>
            <p class="bc-sub">
              {{
                t("reports.methods.brandsSub", {
                  amount: say(cards.amount),
                  payments: t("reports.methods.cardPayments", { n: words.count(cards.count) }, cards.count),
                })
              }}
            </p>
          </div>
        </div>
        <div class="card-body">
          <HBars v-if="brands.length > 0" :rows="brands" />
          <p v-else class="text-body-secondary mb-0">
            {{ t("reports.methods.noCards", { when: words.when(span.name) }) }}
          </p>
        </div>
      </div>
    </div>
    <div class="col-12">
      <div class="card" data-test="by-method">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.methods.byMethod") }}</h2>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.methods.method") }}</th>
                <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.methods.payments") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.amount") }}</th>
                <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.share") }}</th>
                <th scope="col" class="bc-money d-none d-lg-table-cell">{{ t("reports.methods.byAutopay") }}</th>
                <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.feesCollected") }}</th>
                <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.providersFees") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="report.ways.length === 0">
                <td colspan="7" class="text-body-secondary">
                  {{ t("reports.methods.nothing", { when: words.when(span.name) }) }}
                </td>
              </tr>
              <tr v-for="w in report.ways" :key="`${w.method}-${w.provider}`">
                <td>
                  <span class="d-inline-flex align-items-start gap-2"
                    ><i
                      :class="`bi bi-${payments.icon(w.method)} flex-none mt-1 text-body-secondary`"
                      aria-hidden="true"
                    ></i
                    ><span
                      ><span class="fw-semibold">{{ payments.methodName(w.method) }}</span
                      ><span class="bc-cell-sub">{{ ways.through(w.provider) }}</span></span
                    ></span
                  >
                </td>
                <td class="bc-money d-none d-sm-table-cell">{{ words.count(w.payments) }}</td>
                <td class="bc-money">{{ say(w.amount) }}</td>
                <td class="bc-money d-none d-sm-table-cell">{{ words.share(w.amount, report.collected.amount) }}</td>
                <td class="bc-money d-none d-lg-table-cell">
                  <template v-if="w.autopay">{{ words.count(w.autopay) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money d-none d-md-table-cell">
                  <template v-if="w.provider && w.fees">{{ say(w.fees) }}</template>
                  <span v-else-if="w.provider" class="text-body-secondary">{{ t("reports.noFee") }}</span>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money d-none d-md-table-cell">
                  <template v-if="w.provider">{{ say(w.kept) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td>{{ t("reports.total") }}</td>
                <td class="bc-money d-none d-sm-table-cell">{{ words.count(report.collected.count) }}</td>
                <td class="bc-money">{{ say(report.collected.amount) }}</td>
                <td class="bc-money d-none d-sm-table-cell">
                  {{ words.share(report.collected.amount, report.collected.amount) }}
                </td>
                <td class="bc-money d-none d-lg-table-cell">{{ words.count(autopay) }}</td>
                <td class="bc-money d-none d-md-table-cell">{{ say(fees) }}</td>
                <td class="bc-money d-none d-md-table-cell">{{ say(kept) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
        <div v-if="footLine" class="card-footer bg-transparent">
          <p class="small text-body-secondary mb-0">
            {{ footLine }}
            <RouterLink :to="{ name: 'admin-reports', params: { report: 'fees' }, query: $route.query }">{{
              t("reports.methods.seeFees")
            }}</RouterLink>.
          </p>
        </div>
      </div>
    </div>
  </div>
</template>
