<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { changeRate, type Region, type TaxPage } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { calendarDay } from "@/utils/dates";

// Change of a listed state's sales tax: its new rate and the day it starts, today at the earliest. A document issued
// before that day keeps the rate it was issued with, which is why a state's rate changes from a day and is not edited.
// With a change set already, the form starts from it, to move it or to take it back (the state's own rate typed for its
// day). It answers with the page as the change left it, which the page is told once the window has gone (saved).
// The list names the open quotes the rate taxes, each with the customer it is to, which show the rate they were sent
// with until they are sent again; the invoices they make are taxed on their own day.
//
// The drawing's list also names the subscriptions the new rate reaches; they join it with what they name.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ region: Region | null; today: string }>();
const emit = defineEmits<{ saved: [page: TaxPage, said: string, detail: string] }>();
const { t, locale } = useI18n();
const words = useTaxWords();
const ids = { rate: useId(), rateHelp: useId(), from: useId(), fromHelp: useId() };
const rateField = useTemplateRef<HTMLInputElement>("rateField");

const form = reactive({ rate: "", from: "" });
const busy = ref(false);
const error = reactive({ field: "", message: "" });
const fieldError = (field: string): string => (error.field === field ? error.message : "");

// New Year's Day after today, the day most rates change on, is where the form starts when no change is set.
const newYear = (): string => `${Number(props.today.slice(0, 4)) + 1}-01-01`;

watch(open, (now) => {
  if (!now) {
    return;
  }
  const next = props.region?.next;
  Object.assign(form, { rate: next ? next.rate : "", from: next ? next.from : newYear() });
  Object.assign(error, { field: "", message: "" });
});

const state = computed(() => (props.region ? words.state(props.region.region) : ""));
// The rate the state's towns add, when they all add the same one, which the list names as staying as it is.
const townsRate = computed(() => {
  const rates = new Set(props.region?.locals.map((l) => Number(l.rate)));
  return rates.size === 1 ? words.percent(String([...rates][0])) : "";
});
// The open quotes by number and customer, three at most, and past that two and how many more.
const quotes = computed(() => {
  const each = (props.region?.quotes ?? []).map((q) => t("taxes.quoteNamed", { ...q }));
  const named = each.length > 3 ? [...each.slice(0, 2), t("taxes.moreQuotes", { n: each.length - 2 })] : each;
  return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(named);
});
// typed is the rate as typed, without the % a person may add: "6.5%" is 6.5, as the server reads it.
const typed = (): string => form.rate.trim().replace(/%$/, "").trim();

// said is what to tell the person once the change is made: when the new rate starts, or, for the state's own rate
// typed for the day a change was set for, that the change is taken back.
function said(r: Region): [string, string] {
  const date = calendarDay(form.from);
  if (r.next && form.from === r.next.from && Number(typed()) === Number(r.rate)) {
    return [
      t("taxes.rateTakenBack", { state: state.value, rate: words.percent(r.rate) }),
      t("taxes.rateTakenBackMore", { date }),
    ];
  }
  const rate = words.percent(typed());
  if (form.from === props.today) {
    return [t("taxes.rateChangedToday", { state: state.value, rate }), ""];
  }
  return [t("taxes.rateChanged", { state: state.value, rate, date }), ""];
}

// What the change answered, kept until the window has gone.
let answer: { page: TaxPage; said: string; detail: string } | null = null;

async function change(): Promise<void> {
  const r = props.region;
  if (!r || busy.value) {
    return;
  }
  const [message, detail] = said(r);
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    answer = { page: await changeRate(r.id, { rate: typed(), from: form.from }), said: message, detail };
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the change was being saved: it was saved all the same, and the page shows it now.
      closed();
    }
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (answer) {
    emit("saved", answer.page, answer.said, answer.detail);
    answer = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('taxes.changeTitle', { state })"
    @submit="change"
    @shown="rateField?.focus()"
    @closed="closed"
  >
    <template v-if="region">
      <div v-if="error.message && !['rate', 'from'].includes(error.field)" class="alert alert-danger" role="alert">
        {{ error.message }}
      </div>
      <div class="row g-3">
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
              placeholder="0.000"
              autocomplete="off"
              :aria-describedby="ids.rateHelp"
              required
            />
            <span class="input-group-text">%</span>
            <div v-if="fieldError('rate')" class="invalid-feedback">{{ fieldError("rate") }}</div>
          </div>
          <div :id="ids.rateHelp" class="form-text">{{ t("taxes.nowRate", { rate: words.percent(region.rate) }) }}</div>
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
            {{ t("taxes.fromHelp", { rate: words.percent(region.rate) }) }}
          </div>
        </div>
      </div>
      <ul class="ps-3 mt-3 mb-0">
        <li>{{ t("taxes.changeFor", { state, n: region.customers }, region.customers) }}</li>
        <li v-if="region.locals.length > 0">
          {{ townsRate ? t("taxes.changeTownsRate", { rate: townsRate }) : t("taxes.changeTowns") }}
        </li>
        <li>{{ t("taxes.changeSent") }}</li>
        <li v-if="region.quotes.length > 0">
          {{ t("taxes.changeQuotes", { quotes }, region.quotes.length) }}
        </li>
      </ul>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !region || !form.from">
        {{ form.from ? t("taxes.changeFrom", { date: calendarDay(form.from) }) : t("taxes.change") }}
      </button>
    </template>
  </BaseModal>
</template>
