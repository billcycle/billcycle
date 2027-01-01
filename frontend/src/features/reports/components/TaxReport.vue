<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import KpiTile from "@/components/KpiTile.vue";
import type { Span, Tax, TaxRate } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { inRow } from "@/utils/lists";

// Tax collected, as drawn: the tax on the invoices paid over the period, less the credit notes' issued in it, from each
// invoice's own tax lines; what it was on, of all the sales; what is still to collect on the invoices not yet paid; and
// the customers marked exempt. Then each rate charged, a state's with its registration and its towns' under it, another
// country's tax by its place and name with its registration, or the one-rate way's named rates; the customers who
// account for a tax themselves, when there are any, by their Tax IDs, which are not drawn; each quarter, by the day the
// invoices were paid; and how tax is worked out now, as Settings › Taxes sets it, with the exempt customers and what
// they were billed.
//
// Where Settings › Taxes counts tax when an invoice is issued, it is the tax charged on the invoices issued over the
// period, paid or not, and the page says so in the same places. That is not drawn.
//
// What is taxed is said as BillCycle taxes it: the lines marked taxable, whatever they are, where the drawing named
// products against services. A town's rate is its local tax, as Settings › Taxes calls it.
const props = defineProps<{ report: Tax }>();
const { t, locale } = useI18n();
const words = useReportWords();
const tax = useTaxWords();

const span = computed(() => props.report.period as Span);
const say = (minor: number): string => words.amount(minor, props.report.currency);
const byLocation = computed(() => props.report.by === "location");
// counted is what a figure is called by when tax counts: "Tax collected", or "Tax charged".
const counted = (name: string): string =>
  t(`reports.tax.counted.${props.report.counts}.${name}`, { when: words.when(span.value.name) });

const tiles = computed(() => {
  const r = props.report;
  return [
    {
      label: counted("tax"),
      value: say(r.collected),
      sub: counted("on"),
      icon: "percent",
    },
    {
      label: t("reports.tax.taxable"),
      value: say(r.taxable),
      sub: t("reports.tax.taxableSub", { amount: say(r.sales) }),
      icon: "box-seam",
    },
    {
      label: t("reports.tax.toCollect"),
      value: say(r.to_collect),
      sub: t("reports.tax.toCollectSub"),
      icon: "hourglass-split",
      to: { name: "admin-invoices" },
    },
    {
      label: t("reports.tax.exempt"),
      value: words.count(r.exempt.length),
      sub: r.exempt.length > 0 ? inRow(r.exempt.map((e) => e.name)) : t("reports.tax.noneExempt"),
    },
  ];
});

// where is a rate's row as the table names it: a state by its name, with its registration under it; a town by its
// name, its local tax under it; another country's tax by its place and name, "Quebec QST", with its registration; a
// named rate by its name.
function where(r: TaxRate): { main: string; sub: string } {
  switch (r.kind) {
    case "state":
      return { main: tax.state(r.region), sub: r.registration };
    case "local":
      return { main: r.town, sub: t("reports.tax.localTax") };
    case "place":
      return { main: tax.inPlace(r), sub: r.registration };
    default:
      return { main: r.name, sub: "" };
  }
}

// left is the tax a customer accounts for themselves, by its place: "Germany VAT".
const left = (r: Tax["reversed"][number]): string => tax.inPlace({ kind: "reverse", region: r.region, name: r.tax });

const list = (names: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(names);

// How tax is worked out now, a line to each state listed with its rate and its towns', to each other place with its
// taxes, and to the European Union when its VAT is charged; or a line to each named rate.
const how = computed(() => {
  const r = props.report;
  if (!byLocation.value) {
    return r.named.map((n) => ({
      key: n.name,
      label: n.name,
      value: n.default ? t("reports.tax.defaultRate", { rate: tax.percent(n.rate) }) : tax.percent(n.rate),
    }));
  }
  const lines = r.regions.map((g) => {
    // The towns by their rate, as most states' towns add one rate: "1% in 6 towns".
    const towns = [...new Set(g.locals.map((l) => l.rate))].map((rate) => {
      const n = g.locals.filter((l) => l.rate === rate).length;
      return t("reports.tax.inTowns", {
        rate: tax.percent(rate),
        towns: t("reports.tax.towns", { n: words.count(n) }, n),
      });
    });
    let value = tax.untaxed(g) ? t("reports.tax.noSalesTax") : tax.charged(g.taxes);
    if (towns.length > 0) {
      value = t("reports.tax.plus", { rate: value, towns: list(towns) });
    }
    return { key: `${g.country}-${g.region}`, label: tax.listed(g.country, g.region), value };
  });
  if (r.eu) {
    const { country, rate } = r.eu;
    const value = country
      ? t("reports.tax.euOurs", { country: tax.country(country), rate: tax.percent(rate) })
      : t("reports.tax.euTheirs");
    lines.push({ key: "eu", label: t("reports.tax.eu"), value });
  }
  return [...lines, { key: "", label: t("reports.tax.elsewhere"), value: t("reports.tax.noneElsewhere") }];
});
const localLines = computed(() =>
  byLocation.value
    ? props.report.regions
        .filter((g) => g.locals.length > 0)
        .map((g) =>
          t("reports.tax.chargedIn", { state: tax.state(g.region), towns: list(g.locals.map((l) => l.town)) }),
        )
    : [],
);
const certified = computed(() => props.report.exempt.every((e) => e.certificate));
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-xl-8">
      <div class="vstack gap-4">
        <div class="card" data-test="by-rate">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ byLocation ? t("reports.tax.byRegion") : t("reports.tax.byRate") }}</h2>
              <p class="bc-sub">{{ byLocation ? t("reports.tax.byRegionSub") : t("reports.tax.byRateSub") }}</p>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("reports.tax.where") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.tax.rate") }}</th>
                  <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.invoicesHead") }}</th>
                  <th scope="col" class="bc-money d-none d-lg-table-cell">{{ t("reports.tax.taxableHead") }}</th>
                  <th scope="col" class="bc-money">{{ counted("head") }}</th>
                  <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.tax.toCollect") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="report.rates.length === 0">
                  <td colspan="6" class="text-body-secondary">{{ t("reports.tax.nothing") }}</td>
                </tr>
                <tr v-for="r in report.rates" :key="`${r.kind}-${r.region}-${r.town}-${r.name}-${r.rate}`">
                  <td>
                    <div :class="{ 'ps-3': r.kind === 'local' }">
                      <span class="fw-semibold">{{ where(r).main }}</span><span
                        v-if="where(r).sub"
                        class="bc-cell-sub"
                        >{{ where(r).sub }}</span
                      ><span v-if="r.to_collect" class="bc-cell-sub d-sm-none">{{
                        t("reports.tax.stillToCollect", { amount: say(r.to_collect) })
                      }}</span>
                    </div>
                  </td>
                  <td class="bc-money">{{ tax.percent(r.rate) }}</td>
                  <td class="bc-money d-none d-md-table-cell">
                    <template v-if="r.invoices">{{ words.count(r.invoices) }}</template>
                    <span v-else class="text-body-secondary">{{ words.count(0) }}</span>
                  </td>
                  <td class="bc-money d-none d-lg-table-cell">
                    <template v-if="r.taxable">{{ say(r.taxable) }}</template>
                    <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                  </td>
                  <td class="bc-money">
                    <template v-if="r.collected">{{ say(r.collected) }}</template>
                    <span v-else class="text-body-secondary">{{ say(0) }}</span>
                  </td>
                  <td class="bc-money d-none d-sm-table-cell">
                    <template v-if="r.to_collect">{{ say(r.to_collect) }}</template>
                    <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                  </td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ t("reports.total") }}</td>
                  <td class="bc-money"></td>
                  <td class="bc-money d-none d-md-table-cell">{{ words.count(report.invoices) }}</td>
                  <td class="bc-money d-none d-lg-table-cell">{{ say(report.taxable) }}</td>
                  <td class="bc-money">{{ say(report.collected) }}</td>
                  <td class="bc-money d-none d-sm-table-cell">{{ say(report.to_collect) }}</td>
                </tr>
              </tfoot>
            </table>
          </div>
        </div>
        <div v-if="report.reversed.length > 0" class="card" data-test="reversed">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("reports.tax.reversed") }}</h2>
              <p class="bc-sub">{{ t("reports.tax.reversedSub") }}</p>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("reports.customer") }}</th>
                  <th scope="col" class="d-none d-sm-table-cell">{{ t("reports.tax.reversedTax") }}</th>
                  <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.invoicesHead") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.tax.reversedBilled") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="r in report.reversed" :key="`${r.slug}-${r.tax_id}-${r.region}-${r.tax}`">
                  <td>
                    <RouterLink :to="{ name: 'admin-customer', params: { slug: r.slug } }" class="fw-semibold">{{
                      r.name
                    }}</RouterLink>
                    <span v-if="r.tax_id" class="bc-cell-sub">{{ r.tax_id }}</span>
                    <span class="bc-cell-sub d-sm-none">{{ left(r) }}</span>
                  </td>
                  <td class="d-none d-sm-table-cell">{{ left(r) }}</td>
                  <td class="bc-money d-none d-md-table-cell">{{ words.count(r.invoices) }}</td>
                  <td class="bc-money">{{ say(r.billed) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <div class="card" data-test="by-quarter">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("reports.tax.byQuarter") }}</h2>
              <p class="bc-sub">{{ counted("byQuarter") }}</p>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("reports.tax.quarter") }}</th>
                  <th scope="col" class="bc-money d-none d-sm-table-cell">{{ counted("invoices") }}</th>
                  <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.tax.sales") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.tax.taxableHead") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.tax.taxHead") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="q in report.quarters" :key="q.quarter">
                  <td>{{ words.quarter(q.quarter) }}</td>
                  <td class="bc-money d-none d-sm-table-cell">{{ words.count(q.invoices) }}</td>
                  <td class="bc-money d-none d-md-table-cell">{{ say(q.sales) }}</td>
                  <td class="bc-money">{{ say(q.taxable) }}</td>
                  <td class="bc-money">{{ say(q.tax) }}</td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ words.whole(span.name) }}</td>
                  <td class="bc-money d-none d-sm-table-cell">{{ words.count(report.counted) }}</td>
                  <td class="bc-money d-none d-md-table-cell">{{ say(report.sales) }}</td>
                  <td class="bc-money">{{ say(report.taxable) }}</td>
                  <td class="bc-money">{{ say(report.collected) }}</td>
                </tr>
              </tfoot>
            </table>
          </div>
        </div>
      </div>
    </div>
    <div class="col-xl-4">
      <div class="card" data-test="how">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.tax.how") }}</h2>
            <p class="bc-sub">{{ byLocation ? t("reports.tax.howByLocation") : t("reports.tax.howOneRate") }}</p>
          </div>
        </div>
        <div class="card-body">
          <div v-for="line in how" :key="line.key" class="bc-row-line">
            <span class="text-body-secondary">{{ line.label }}</span><span class="text-end">{{ line.value }}</span>
          </div>
          <div class="bc-row-line">
            <span class="text-body-secondary">{{ t("reports.tax.taxed") }}</span><span class="text-end">{{
              t("reports.tax.taxedLines")
            }}</span>
          </div>
          <div class="bc-row-line">
            <span class="text-body-secondary"
              ><span class="text-nowrap">{{ t("reports.tax.notTaxed") }}</span></span
            ><span class="text-end">{{ t("reports.tax.notTaxedLines") }}</span>
          </div>
          <p
            v-for="(line, i) in localLines"
            :key="i"
            class="small text-body-secondary mb-2"
            :class="{ 'mt-3': i === 0 }"
          >
            {{ line }}
          </p>
          <template v-if="report.exempt.length > 0">
            <p class="small text-body-secondary mb-2" :class="{ 'mt-3': localLines.length === 0 }">
              {{ certified ? t("reports.tax.exemptOnFile") : t("reports.tax.exemptList") }}
            </p>
            <ul class="small mb-3 ps-3">
              <li v-for="e in report.exempt" :key="e.slug">
                {{
                  t("reports.tax.exemptBilled", {
                    name: e.name,
                    invoices: t("reports.invoices", { n: words.count(e.invoices) }, e.invoices),
                    amount: say(e.billed),
                  })
                }}
              </li>
            </ul>
          </template>
          <p v-else class="small text-body-secondary mb-3" :class="{ 'mt-3': localLines.length === 0 }">
            {{ t("reports.tax.noneExemptLine") }}
          </p>
          <p class="small mb-0">
            <RouterLink :to="{ name: 'admin-settings-taxes' }">{{ t("reports.tax.settings") }}</RouterLink>
            {{ t("reports.tax.settingsSets") }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>
