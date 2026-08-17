<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import {
  getAging,
  getFees,
  getMethods,
  getMrr,
  getRevenue,
  getTax,
  getTime,
  periods,
  reports,
  type Answers,
  type Period,
  type Report,
} from "@/features/reports/api";
import AgingReport from "@/features/reports/components/AgingReport.vue";
import FeesReport from "@/features/reports/components/FeesReport.vue";
import MethodsReport from "@/features/reports/components/MethodsReport.vue";
import MrrReport from "@/features/reports/components/MrrReport.vue";
import RevenueReport from "@/features/reports/components/RevenueReport.vue";
import TaxReport from "@/features/reports/components/TaxReport.vue";
import TimeReport from "@/features/reports/components/TimeReport.vue";
import { useReportCsv } from "@/features/reports/composables/useReportCsv";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { csv, download } from "@/utils/csv";
import { longDay } from "@/utils/dates";

// Reports: the figures behind the business, for whoever reads the records, each report a tab at an address of its own
// (/reports/revenue), as drawn: Revenue, Aging, Monthly recurring, By method, Tax collected, Fees collected and Time.
// Each is of a period (?period=, this year when none is asked), but Aging and Time, which are of today, and in one
// currency (?currency=usd, the business's when none is asked): every currency is reported on its own and nothing is
// converted, and the line under the tabs says so. Changing the period or the currency changes the address, and a tab keeps both, so that the browser's
// Back goes to what was shown before. Download CSV gives the report shown as a CSV, with its tables' columns.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useReportWords();
const files = useReportCsv();

const report = computed<Report>(() => {
  const r = route.params.report;
  return reports.find((x) => x === r) ?? "revenue";
});
const period = computed<Period>(() => periods.find((p) => p === route.query.period) ?? "this-year");
const currency = computed(() => (typeof route.query.currency === "string" ? route.query.currency.toUpperCase() : ""));
const periodic = computed(() => report.value !== "aging" && report.value !== "time");

// read is the report asked for, with its name, so that the tab shown is never given another's figures while the next
// is on its way.
type Read = { [R in Report]: { report: R; answer: Answers[R] } }[Report];
async function read(r: Report, p: Period, c: string): Promise<Read> {
  switch (r) {
    case "revenue":
      return { report: r, answer: await getRevenue(p, c) };
    case "aging":
      return { report: r, answer: await getAging(c) };
    case "mrr":
      return { report: r, answer: await getMrr(p, c) };
    case "methods":
      return { report: r, answer: await getMethods(p, c) };
    case "tax":
      return { report: r, answer: await getTax(p, c) };
    case "fees":
      return { report: r, answer: await getFees(p, c) };
    default:
      return { report: r, answer: await getTime(c) };
  }
}
const load = useLoad(() => read(report.value, period.value, currency.value));
onMounted(() => void load.load());
watch([report, period, currency], () => void load.load());

const shown = computed(() => {
  const d = load.data.value;
  return d && d.report === report.value ? d : null;
});
const answer = computed(() => shown.value?.answer ?? null);
const currencies = computed(() => answer.value?.currencies ?? []);

// The line under the title: what the report shown is of.
const sub = computed(() => {
  const s = shown.value;
  if (!s) {
    return "";
  }
  const a = s.answer;
  switch (s.report) {
    case "revenue":
      return t("reports.subs.revenue", { span: words.span(s.answer.period!, a.today) });
    case "aging":
      return t("reports.subs.aging", { day: longDay(a.today) });
    case "mrr":
      return t("reports.subs.mrr", { when: words.when(s.answer.period!.name) });
    case "methods":
      return t("reports.subs.methods", { when: words.when(s.answer.period!.name) });
    case "tax":
      return s.answer.by === "location"
        ? t("reports.subs.tax", { when: words.when(s.answer.period!.name) })
        : t("reports.subs.taxOneRate", { when: words.when(s.answer.period!.name) });
    case "fees":
      return t("reports.subs.fees");
    default:
      return t("reports.subs.time");
  }
});

const tabs = computed(() =>
  reports.map((r) => ({
    id: r,
    label: t(`reports.names.${r}`),
    to: { name: "admin-reports", params: { report: r }, query: route.query },
  })),
);

// choose changes what the report is of, by its address.
function choose(name: "period" | "currency", value: string): void {
  void router.push({ query: { ...route.query, [name]: name === "currency" ? value.toLowerCase() : value } });
}

function save(): void {
  const s = shown.value;
  if (s) {
    download(files.file(s.report, s.answer), csv(files.rows(s.report, s.answer, sub.value)));
  }
}
</script>

<template>
  <PageHead :title="t('reports.title')" :sub="sub">
    <template #actions>
      <select
        v-if="periodic"
        class="form-select w-auto"
        :aria-label="t('reports.period')"
        :value="period"
        @change="choose('period', ($event.target as HTMLSelectElement).value)"
      >
        <option v-for="p in periods" :key="p" :value="p">{{ t(`reports.periods.${p}`) }}</option>
      </select>
      <select
        class="form-select w-auto"
        :aria-label="t('reports.currency')"
        :value="answer?.currency ?? currency"
        :disabled="currencies.length === 0"
        @change="choose('currency', ($event.target as HTMLSelectElement).value)"
      >
        <option v-for="c in currencies" :key="c" :value="c">{{ c }}</option>
      </select>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="!shown"
        @click="save"
      >
        <i class="bi bi-download" aria-hidden="true"></i>{{ t("reports.download") }}
      </button>
    </template>
  </PageHead>
  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('reports.tabs')">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.id"
        :to="tab.to"
        class="nav-link"
        :class="{ active: tab.id === report }"
        :aria-current="tab.id === report ? 'page' : undefined"
      >
        {{ tab.label }}
      </RouterLink>
    </nav>
  </div>
  <div v-if="load.error.value" class="alert alert-danger" role="alert">{{ load.error.value }}</div>
  <template v-if="shown">
    <p class="small text-body-secondary d-flex gap-2 mb-3" data-test="currency-line">
      <i class="bi bi-currency-exchange flex-none mt-1" aria-hidden="true"></i
      ><span>{{
        shown.answer.currencies.length > 1
          ? t("reports.inSome", { currency: shown.answer.currency })
          : t("reports.inOne", { currency: shown.answer.currency })
      }}</span>
    </p>
    <RevenueReport v-if="shown.report === 'revenue'" :report="shown.answer" />
    <AgingReport v-else-if="shown.report === 'aging'" :report="shown.answer" />
    <MrrReport v-else-if="shown.report === 'mrr'" :report="shown.answer" />
    <MethodsReport v-else-if="shown.report === 'methods'" :report="shown.answer" />
    <TaxReport v-else-if="shown.report === 'tax'" :report="shown.answer" />
    <FeesReport v-else-if="shown.report === 'fees'" :report="shown.answer" />
    <TimeReport v-else :report="shown.answer" />
  </template>
</template>
