<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";

import SettingsSection from "@/components/SettingsSection.vue";
import type { EUCountry, TaxPage } from "@/features/taxes/api";
import ChoiceRadios from "@/features/taxes/components/ChoiceRadios.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { calendarDay } from "@/utils/dates";
import { sentences } from "@/utils/lists";

// Settings › Taxes' VAT in the European Union, as drawn: whether it is charged, the number it is charged under, and the
// rate of each country, of which the likeliest are shown until all are asked for. What it charges are settings, saved
// with the page (row says of each what SettingRow shows); a country's rate changes from a day in a window of its own,
// as any other tax's does.
//
// Whose rate a customer in another country pays is not drawn. A business with a VAT number of one of the countries may
// charge its own country's while it sells little to the others, and charges it for most services whoever they are for.
const charge = defineModel<boolean>("charge", { required: true });
const number = defineModel<string>("number", { required: true });
const consumers = defineModel<string>("consumers", { required: true });
const reverse = defineModel<boolean>("reverse", { required: true });
const props = defineProps<{ page: TaxPage; canChange: boolean; row: (name: string) => object }>();
const emit = defineEmits<{ reset: [name: string]; change: [country: EUCountry] }>();
const { t } = useI18n();
const words = useTaxWords();

// How many countries are shown before all are asked for, and which come first when none stands out: the drawing's six.
const FEW = 6;
const LIKELY = ["DE", "FR", "IE", "IT", "NL", "ES"];

const countries = computed(() =>
  props.page.eu.countries
    .map((c) => ({ ...c, name: words.country(c.country) }))
    .sort((a, b) => a.name.localeCompare(b.name)),
);
// home is the country the VAT number is of, by its letters, which are EL for Greece: "" for a number of none.
const home = computed(() => {
  const letters = number.value.trim().slice(0, 2).toUpperCase();
  return countries.value.find((c) => c.country === (letters === "EL" ? "GR" : letters)) ?? null;
});
const ours = computed(() => consumers.value === "our_rate" && home.value !== null);

const all = ref(false);
// The countries shown: the business's own alone when everybody pays its rate; else those with something to see first,
// which are its own, those with customers, and those whose rate was changed or will; and then the likeliest.
const shown = computed(() => {
  if (ours.value) {
    return countries.value.filter((c) => c === home.value);
  }
  if (all.value) {
    return countries.value;
  }
  const first = countries.value.filter((c) => c === home.value || c.customers > 0 || c.own || c.next);
  const more = countries.value.filter((c) => LIKELY.includes(c.country) && !first.includes(c));
  const few = [...first, ...more.slice(0, Math.max(FEW - first.length, 0))];
  return countries.value.filter((c) => few.includes(c));
});
const hidden = computed(() => (ours.value ? 0 : countries.value.length - shown.value.length));
const changed = computed(() => countries.value.filter((c) => c.own).map((c) => c.name));

const sub = computed(() => {
  const n = props.page.eu.customers;
  return sentences([t("taxes.euAbout"), charge.value ? t("taxes.euOn", { n }, n) : t("taxes.euOff", { n }, n)]);
});
const consumerOptions = computed(() => [
  { value: "their_rate", label: t("taxes.euTheirs") },
  {
    value: "our_rate",
    label: home.value ? t("taxes.euOurs", { country: home.value.name }) : t("taxes.euOursUnknown"),
    help: t("taxes.euOursHelp"),
  },
]);
</script>

<template>
  <SettingsSection :title="t('taxes.eu')" :sub="sub">
    <SettingRow
      v-slot="c"
      v-bind="row('tax_eu_vat')"
      :title="t('taxes.euCharge')"
      :help="t('taxes.euChargeHelp')"
      @reset="emit('reset', 'tax_eu_vat')"
    >
      <div class="form-check form-switch">
        <input
          :id="`${c.labelledby}-switch`"
          v-model="charge"
          class="form-check-input"
          type="checkbox"
          role="switch"
          :aria-describedby="c.describedby"
        />
        <label class="form-check-label" :for="`${c.labelledby}-switch`">{{ t("taxes.euChargeSwitch") }}</label>
      </div>
    </SettingRow>
    <SettingRow
      v-slot="c"
      v-bind="row('tax_eu_number')"
      :title="t('taxes.euNumber')"
      :help="t('taxes.euNumberHelp')"
      @reset="emit('reset', 'tax_eu_number')"
    >
      <input
        v-model="number"
        class="form-control"
        :class="{ 'is-invalid': c.invalid }"
        :placeholder="t('taxes.euNone')"
        autocomplete="off"
        :aria-labelledby="c.labelledby"
        :aria-describedby="c.describedby"
      />
    </SettingRow>
    <SettingRow
      v-if="home || consumers === 'our_rate'"
      v-slot="c"
      v-bind="row('tax_eu_consumers')"
      :title="t('taxes.euConsumers')"
      :help="t('taxes.euConsumersHelp')"
      @reset="emit('reset', 'tax_eu_consumers')"
    >
      <ChoiceRadios
        v-model="consumers"
        :options="consumerOptions"
        :labelledby="c.labelledby"
        :describedby="c.describedby"
      />
    </SettingRow>
    <SettingRow :title="t('taxes.euRates')" :help="ours ? t('taxes.euRatesOurs') : t('taxes.euRatesHelp')">
      <div class="table-responsive">
        <table class="table table-sm align-middle mb-2" data-test="eu-rates">
          <thead class="visually-hidden">
            <tr>
              <th scope="col">{{ t("taxes.country") }}</th>
              <th scope="col">{{ t("taxes.rate") }}</th>
              <th v-if="canChange" scope="col">{{ t("taxes.actions") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in shown" :key="c.country">
              <td>
                {{ c.name }}
                <div v-if="c.customers > 0" class="small text-body-secondary">
                  {{ t("taxes.euCustomers", { n: c.customers }, c.customers) }}
                </div>
              </td>
              <td class="bc-money">
                {{ words.percent(c.rate) }}
                <div v-if="c.next" class="small text-body-secondary text-wrap">
                  {{ t("taxes.from", { rate: words.percent(c.next.rate), date: calendarDay(c.next.from) }) }}
                </div>
                <div v-if="c.rate !== c.standard" class="small text-body-secondary text-wrap">
                  {{ t("taxes.euStandard", { rate: words.percent(c.standard) }) }}
                </div>
              </td>
              <td v-if="canChange" class="text-end">
                <button
                  type="button"
                  class="btn btn-sm btn-link p-0"
                  :aria-label="t('taxes.changeState', { state: c.name })"
                  @click="emit('change', c)"
                >
                  {{ t("taxes.change") }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!ours" class="d-flex flex-wrap align-items-center gap-2">
        <button v-if="hidden > 0" type="button" class="btn btn-sm btn-outline-secondary" @click="all = true">
          {{ t("taxes.euShowAll", { n: hidden }) }}
        </button>
        <button v-else type="button" class="btn btn-sm btn-outline-secondary" @click="all = false">
          {{ t("taxes.euShowFew") }}
        </button>
        <span class="small text-body-secondary">{{ t("taxes.euInAll", { n: countries.length }) }}</span>
      </div>
      <template #source>
        <span>{{
          changed.length > 0
            ? t("taxes.euChanged", { countries: words.few(changed) })
            : t("settings.source.default", { value: t("taxes.said.euRates") })
        }}</span>
      </template>
    </SettingRow>
    <SettingRow
      v-slot="c"
      v-bind="row('tax_eu_reverse_charge')"
      :title="t('taxes.euReverse')"
      :help="t('taxes.euReverseHelp')"
      @reset="emit('reset', 'tax_eu_reverse_charge')"
    >
      <div class="form-check form-switch">
        <input
          :id="`${c.labelledby}-switch`"
          v-model="reverse"
          class="form-check-input"
          type="checkbox"
          role="switch"
          :aria-describedby="`${c.labelledby}-more ${c.describedby}`"
        />
        <label class="form-check-label" :for="`${c.labelledby}-switch`">{{ t("taxes.euReverseSwitch") }}</label>
        <div :id="`${c.labelledby}-more`" class="form-text mt-0">{{ t("taxes.euReverseMore") }}</div>
      </div>
    </SettingRow>
  </SettingsSection>
</template>
