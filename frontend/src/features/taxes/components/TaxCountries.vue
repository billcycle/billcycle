<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import type { Region, TaxPage } from "@/features/taxes/api";
import TaxElsewhere from "@/features/taxes/components/TaxElsewhere.vue";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { calendarDay } from "@/utils/dates";

// Settings › Taxes' other countries: each country outside the United States, or region of one, where the business is
// registered to collect tax, with every tax charged there by its name, its rate today, the next change set for it and
// the number it is collected under; how many customers are there; and then everywhere else. It is not drawn, and follows
// the drawing's United States: the same columns, and the same Change and Edit beside each place. A place's taxes are a
// row each, so that each is beside its own number.
const props = defineProps<{ page: TaxPage; canChange: boolean; euCharged: boolean }>();
const emit = defineEmits<{ add: []; change: [region: Region]; edit: [region: Region] }>();
const { t } = useI18n();
const words = useTaxWords();

const places = computed(() => props.page.regions.filter((r) => r.country !== "US"));

// under is the quiet line under a place: the country a region is in, or, under a whole country, which of its regions
// charge their own taxes in place of the country's.
function under(r: Region): string {
  if (r.region) {
    return words.country(r.country);
  }
  const own = places.value.filter((x) => x.country === r.country && x.region);
  return own.length > 0
    ? t("taxes.except", { places: words.few(own.map((x) => words.listed(x.country, x.region))) })
    : "";
}
</script>

<template>
  <SettingsSection :title="t('taxes.otherCountries')" :sub="t('taxes.otherCountriesAbout')">
    <div v-if="places.length > 0" class="table-responsive">
      <table class="table align-middle mb-0">
        <thead>
          <tr>
            <th scope="col">{{ t("taxes.place") }}</th>
            <th scope="col" class="bc-money">{{ t("taxes.tax") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("taxes.registration") }}</th>
            <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("taxes.customers") }}</th>
            <th scope="col">
              <span class="visually-hidden">{{ t("taxes.actions") }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-for="r in places" :key="r.id">
            <tr v-for="(x, i) in r.taxes" :key="x.id">
              <td v-if="i === 0" :rowspan="r.taxes.length">
                <span class="fw-semibold">{{ words.listed(r.country, r.region) }}</span>
                <div v-if="under(r)" class="small text-body-secondary">{{ under(r) }}</div>
                <div v-if="r.reverse_charge" class="small text-body-secondary">{{ t("taxes.reverse") }}</div>
              </td>
              <td class="bc-money">
                {{ t("taxes.applied", { name: x.name, rate: words.percent(x.rate) }) }}
                <div v-if="x.next" class="small text-body-secondary text-wrap">
                  {{ t("taxes.from", { rate: words.percent(x.next.rate), date: calendarDay(x.next.from) }) }}
                </div>
              </td>
              <td class="d-none d-md-table-cell">
                <template v-if="x.registration">{{ x.registration }}</template>
                <span v-else class="text-body-secondary text-nowrap">{{ t("taxes.notGiven") }}</span>
              </td>
              <td v-if="i === 0" :rowspan="r.taxes.length" class="bc-money d-none d-md-table-cell">
                {{ r.customers }}
              </td>
              <td v-if="i === 0" :rowspan="r.taxes.length">
                <div
                  v-if="canChange"
                  class="d-flex flex-column flex-md-row align-items-end justify-content-md-end gap-2"
                >
                  <button
                    type="button"
                    class="btn btn-sm btn-outline-secondary"
                    :aria-label="t('taxes.changeState', { state: words.listed(r.country, r.region) })"
                    @click="emit('change', r)"
                  >
                    {{ t("taxes.change") }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm btn-outline-secondary"
                    :aria-label="t('taxes.editRegion', { state: words.listed(r.country, r.region) })"
                    @click="emit('edit', r)"
                  >
                    {{ t("taxes.edit") }}
                  </button>
                </div>
              </td>
            </tr>
          </template>
          <TaxElsewhere :elsewhere="page.elsewhere" />
        </tbody>
      </table>
    </div>
    <p v-else class="bc-set-pad py-3 mb-0 text-body-secondary">
      {{ euCharged ? t("taxes.noCountriesButEu") : t("taxes.noCountries") }}
    </p>
    <div v-if="canChange" class="bc-set-pad py-3 border-top">
      <button
        type="button"
        class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="emit('add')"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("taxes.addCountry") }}
      </button>
    </div>
  </SettingsSection>
</template>
