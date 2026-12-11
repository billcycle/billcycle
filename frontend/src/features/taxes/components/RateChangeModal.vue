<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  changeEURate,
  changeRate,
  type EUCountry,
  type Region,
  type RegionTax,
  resetEURate,
  type TaxPage,
} from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { calendarDay } from "@/utils/dates";

// Change of a listed state's sales tax, or of a tax of a place in another country: its new rate and the day it starts,
// today at the earliest. A document issued before that day keeps the rate it was issued with, which is why a rate
// changes from a day and is not edited. With a change set already, the form starts from it, to move it or to take it
// back (the tax's own rate typed for its day). A place that charges several taxes asks which, the first to begin with.
// It answers with the page as the change left it, which the page is told once the window has gone (saved).
// The list names the open quotes the rate taxes, each with the customer it is to, which show the rate they were sent
// with until they are sent again; the invoices they make are taxed on their own day.
//
// The VAT of a country of the European Union (eu) changes in the same way, and once changed, goes back to the standard
// rate BillCycle keeps of it when asked.
//
// The drawing's list also names the subscriptions the new rate reaches; they join it with what they name.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ region: Region | null; eu?: EUCountry | null; today: string }>();
const emit = defineEmits<{ saved: [page: TaxPage, said: string, detail: string] }>();
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const { t, locale } = useI18n();
const words = useTaxWords();
const ids = { tax: useId(), rate: useId(), rateHelp: useId(), from: useId(), fromHelp: useId() };
const rateField = useTemplateRef<HTMLInputElement>("rateField");

const form = reactive({ tax: 0, rate: "", from: "" });
const busy = ref(false);
const error = reactive({ field: "", message: "" });
const fieldError = (field: string): string => (error.field === field ? error.message : "");

// New Year's Day after today, the day most rates change on, is where the form starts when no change is set.
const newYear = (): string => `${Number(props.today.slice(0, 4)) + 1}-01-01`;

// The place whose tax changes: a listed one, or a country of the European Union, whose one tax is its VAT.
const place = computed<Region | null>(() => {
  const c = props.eu;
  if (!c) {
    return props.region;
  }
  const vat = { id: 0, name: t("taxes.vat"), registration: "", rate: c.rate, next: c.next };
  return { id: 0, region: "", taxes: [vat], locals: [], in_towns: 0, reverse_charge: false, ...c };
});
// The tax being changed, and the form as it starts for it.
const tax = computed(() => place.value?.taxes.find((x) => x.id === form.tax) ?? null);
function start(x: RegionTax | undefined): void {
  const rate = words.rateTyped(x?.next?.rate ?? "");
  Object.assign(form, { tax: x?.id ?? 0, rate, from: x?.next?.from ?? newYear() });
  Object.assign(error, { field: "", message: "" });
}
watch(open, (now) => {
  if (now) {
    start(place.value?.taxes[0]);
  }
});
const chosen = computed({
  get: () => form.tax,
  set: (id: number) => start(place.value?.taxes.find((x) => x.id === id)),
});

const state = computed(() => (place.value ? words.listed(place.value.country, place.value.region) : ""));
// The tax by where it is charged: "Vermont sales tax", "Quebec QST".
const called = computed(() =>
  place.value ? words.taxOf(place.value.country, place.value.region, tax.value?.name ?? "") : "",
);
// The rate the state's towns add, when they all add the same one, which the list names as staying as it is.
const townsRate = computed(() => {
  const rates = new Set(place.value?.locals.map((l) => Number(l.rate)));
  return rates.size === 1 ? words.percent(String([...rates][0])) : "";
});
// The open quotes by number and customer, three at most, and past that two and how many more.
const quotes = computed(() => {
  const each = (place.value?.quotes ?? []).map((q) => t("taxes.quoteNamed", { ...q }));
  const named = each.length > 3 ? [...each.slice(0, 2), t("taxes.moreQuotes", { n: each.length - 2 })] : each;
  return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(named);
});
// typed is the rate as typed, as the server takes it: "6.5%" is 6.5, and so is a German's 6,5.
const typed = (): string => words.rateRead(form.rate);

// said is what to tell the person once the change is made: when the new rate starts, or, for the tax's own rate typed
// for the day a change was set for, that the change is taken back.
function said(x: RegionTax): [string, string] {
  const date = calendarDay(form.from);
  if (x.next && form.from === x.next.from && Number(typed()) === Number(x.rate)) {
    return [
      t("taxes.rateTakenBack", { tax: called.value, rate: words.percent(x.rate) }),
      t("taxes.rateTakenBackMore", { date }),
    ];
  }
  const rate = words.percent(typed());
  if (form.from === props.today) {
    return [t("taxes.rateChangedToday", { tax: called.value, rate }), ""];
  }
  return [t("taxes.rateChanged", { tax: called.value, rate, date }), ""];
}

function change(): void {
  const x = tax.value;
  if (!x || busy.value) {
    return;
  }
  const to = { rate: typed(), from: form.from };
  const country = props.eu?.country;
  void send(() => (country ? changeEURate(country, to) : changeRate(x.id, to)), said(x));
}

function reset(c: EUCountry): void {
  void send(
    () => resetEURate(c.country),
    [t("taxes.euReset", { tax: called.value, rate: words.percent(c.standard) }), ""],
  );
}

async function send(ask: () => Promise<TaxPage>, [message, detail]: [string, string]): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    handOn("saved", await ask(), message, detail);
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('taxes.changeTitle', { tax: called })"
    @submit="change"
    @shown="rateField?.focus()"
    @closed="closed"
  >
    <template v-if="place && tax">
      <div v-if="error.message && !['rate', 'from'].includes(error.field)" class="alert alert-danger" role="alert">
        {{ error.message }}
      </div>
      <div class="row g-3">
        <div v-if="place.taxes.length > 1" class="col-12">
          <label class="form-label" :for="ids.tax">{{ t("taxes.tax") }}</label>
          <select :id="ids.tax" v-model="chosen" class="form-select">
            <option v-for="x in place.taxes" :key="x.id" :value="x.id">{{ x.name }}</option>
          </select>
        </div>
        <div class="col-sm-6">
          <label class="form-label" :for="ids.rate">{{ t("taxes.newRate") }}</label>
          <div class="input-group" :class="{ 'has-validation': fieldError('rate') }">
            <input
              :id="ids.rate"
              ref="rateField"
              v-model="form.rate"
              class="form-control text-end"
              :class="{ 'is-invalid': fieldError('rate') }"
              inputmode="decimal"
              :placeholder="words.rateTyped('0.000')"
              autocomplete="off"
              :aria-describedby="ids.rateHelp"
              required
            />
            <span class="input-group-text">%</span>
            <div v-if="fieldError('rate')" class="invalid-feedback">{{ fieldError("rate") }}</div>
          </div>
          <div :id="ids.rateHelp" class="form-text">
            {{ t("taxes.nowRate", { rate: words.percent(tax.rate) }) }}
            <button
              v-if="eu?.own"
              type="button"
              class="btn btn-sm btn-link p-0 ms-1 align-baseline"
              :disabled="busy"
              @click="reset(eu)"
            >
              {{ t("taxes.euUseStandard", { rate: words.percent(eu.standard) }) }}
            </button>
          </div>
        </div>
        <div class="col-sm-6">
          <label class="form-label" :for="ids.from">{{ t("taxes.fromDay") }}</label>
          <input
            :id="ids.from"
            v-model="form.from"
            type="date"
            class="form-control"
            :class="{ 'is-invalid': fieldError('from') }"
            :min="today"
            :aria-describedby="ids.fromHelp"
            required
          />
          <div v-if="fieldError('from')" class="invalid-feedback">{{ fieldError("from") }}</div>
          <div :id="ids.fromHelp" class="form-text">
            {{ t("taxes.fromHelp", { rate: words.percent(tax.rate) }) }}
          </div>
        </div>
      </div>
      <ul class="ps-3 mt-3 mb-0">
        <li>{{ t("taxes.changeFor", { state, n: place.customers }, place.customers) }}</li>
        <li v-if="place.locals.length > 0">
          {{ townsRate ? t("taxes.changeTownsRate", { rate: townsRate }) : t("taxes.changeTowns") }}
        </li>
        <li>{{ t("taxes.changeSent") }}</li>
        <li v-if="place.quotes.length > 0">
          {{ t("taxes.changeQuotes", { quotes }, place.quotes.length) }}
        </li>
      </ul>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !tax || !form.from">
        {{ form.from ? t("taxes.changeFrom", { date: calendarDay(form.from) }) : t("taxes.change") }}
      </button>
    </template>
  </BaseModal>
</template>
