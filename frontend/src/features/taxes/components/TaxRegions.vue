<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import type { Region, RegionTax, TaxPage } from "@/features/taxes/api";
import TaxElsewhere from "@/features/taxes/components/TaxElsewhere.vue";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { calendarDay } from "@/utils/dates";

// Settings › Taxes' United States: each state the business collects sales tax in, with its rate today and the next
// change set for it, the rates its towns add, its registration number and how many customers are there; then everywhere
// else, where no tax is charged, and who is there, unless other countries are listed, which it then follows. Change sets a state's rate from a day; Edit changes its registration
// and its towns, and takes it off. Whoever may only look sees neither, nor Add a state or region.
//
// The drawing's one Change, beside Vermont, and Edit beside the rest, are both beside every state here: any state's
// rate can change, and any state's towns and registration. They sit side by side, and one above the other on a phone,
// where side by side they would take the width the state's towns are named in.
const props = defineProps<{ page: TaxPage; canChange: boolean }>();
const emit = defineEmits<{ add: []; change: [region: Region]; edit: [region: Region] }>();
const { t } = useI18n();
const words = useTaxWords();

// The towns' rates of a state, the towns of each rate together, in the order the rates were first given.
function byRate(r: Region): [string, string[]][] {
  const out = new Map<string, string[]>();
  for (const l of r.locals) {
    out.set(l.rate, [...(out.get(l.rate) ?? []), l.town]);
  }
  return [...out];
}

const states = computed(() => props.page.regions.filter((r) => r.country === "US"));
const abroad = computed(() => props.page.regions.length > states.value.length);

// salesTax is a state's one tax.
const salesTax = (r: Region): RegionTax => r.taxes[0]!;

// localLine is the quiet line under a state: what its towns add ("Plus 1% local tax in Burlington and Stowe"), or,
// with no towns and no tax of its own, that it has no sales tax.
function localLine(r: Region): string {
  const rates = byRate(r);
  if (rates.length === 0) {
    return words.untaxed(r) ? t("taxes.noSalesTax") : "";
  }
  return rates
    .map(([rate, towns], i) => {
      const said = { rate: words.percent(rate), towns: words.few(towns) };
      return i === 0 ? t("taxes.plusFirst", said) : t("taxes.plusMore", said);
    })
    .join("; ");
}

// there is what a customer in one of its towns pays in all, when its towns add one rate: "7% there".
function there(r: Region): string {
  const rates = byRate(r);
  return rates.length === 1
    ? t("taxes.there", { rate: words.percent(String(Number(salesTax(r).rate) + Number(rates[0]![0]))) })
    : "";
}

// noNumber is why a state has no registration number: one with no sales tax needs none.
const noNumber = (r: Region): string =>
  words.untaxed(r) && r.locals.length === 0 ? t("taxes.notNeeded") : t("taxes.notGiven");

// The line beside Add: how many customers are in a town with a local rate, and the state's name when one state has
// towns' rates. Said only once a state has them.
const inTowns = computed(() => {
  const withTowns = states.value.filter((r) => r.locals.length > 0);
  if (withTowns.length === 0) {
    return "";
  }
  const n = withTowns.reduce((sum, r) => sum + r.in_towns, 0);
  return withTowns.length === 1
    ? t("taxes.inTownsOf", { state: words.state(withTowns[0]!.region), n }, n)
    : t("taxes.inTowns", n);
});
</script>

<template>
  <SettingsSection :title="t('taxes.unitedStates')" :sub="t('taxes.unitedStatesAbout')">
    <div class="table-responsive">
      <table class="table align-middle mb-0">
        <thead>
          <tr>
            <th scope="col">{{ t("taxes.state") }}</th>
            <th scope="col" class="bc-money">{{ t("taxes.rate") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("taxes.registration") }}</th>
            <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("taxes.customers") }}</th>
            <th scope="col">
              <span class="visually-hidden">{{ t("taxes.actions") }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="states.length === 0 && abroad">
            <td colspan="5" class="text-body-secondary">{{ t("taxes.noStates") }}</td>
          </tr>
          <tr v-for="r in states" :key="r.id">
            <td>
              <span class="fw-semibold">{{ words.state(r.region) }}</span>
              <div v-if="localLine(r)" class="small text-body-secondary">{{ localLine(r) }}</div>
            </td>
            <td class="bc-money">
              {{ words.untaxed(r) ? t("taxes.noRate") : words.percent(salesTax(r).rate) }}
              <div v-if="there(r)" class="small text-body-secondary">{{ there(r) }}</div>
              <div v-if="salesTax(r).next" class="small text-body-secondary">
                {{
                  t("taxes.from", {
                    rate: words.percent(salesTax(r).next!.rate),
                    date: calendarDay(salesTax(r).next!.from),
                  })
                }}
              </div>
            </td>
            <td class="d-none d-md-table-cell">
              <template v-if="salesTax(r).registration">{{ salesTax(r).registration }}</template>
              <span v-else class="text-body-secondary text-nowrap">{{ noNumber(r) }}</span>
            </td>
            <td class="bc-money d-none d-md-table-cell">{{ r.customers }}</td>
            <td>
              <div v-if="canChange" class="d-flex flex-column flex-md-row align-items-end justify-content-md-end gap-2">
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary"
                  :aria-label="t('taxes.changeState', { state: words.state(r.region) })"
                  @click="emit('change', r)"
                >
                  {{ t("taxes.change") }}
                </button>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary"
                  :aria-label="t('taxes.editRegion', { state: words.state(r.region) })"
                  @click="emit('edit', r)"
                >
                  {{ t("taxes.edit") }}
                </button>
              </div>
            </td>
          </tr>
          <TaxElsewhere v-if="!abroad" :elsewhere="page.elsewhere" />
        </tbody>
      </table>
    </div>
    <div v-if="canChange || inTowns" class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
      <button
        v-if="canChange"
        type="button"
        class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="emit('add')"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("taxes.addRegion") }}
      </button>
      <span v-if="inTowns" class="small text-body-secondary">{{ inTowns }}</span>
    </div>
  </SettingsSection>
</template>
