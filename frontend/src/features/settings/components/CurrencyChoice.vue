<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

// How customers get their currency, the three settings that say it as one choice: one currency for everyone (choose
// off, currency the one), or each customer chooses from the currencies offered, starting in currency. The two ways'
// own controls show under the way chosen. What is offered is kept while customers do not choose, so that letting them
// choose again offers the same.
//
// The currencies offered are written as the server keeps them: codes between commas, the one new customers start in
// first. The list to tick shows the first six currencies (those admin lists first), then any offered beyond them, and
// Add a currency brings in any of the rest.
//
// The drawing's count of customers in each currency, under the choice, is General's to say, from the counts the
// settings come with: it shows under this once there are customers.
const choose = defineModel<boolean>("choose", { required: true });
const currency = defineModel<string>("currency", { required: true });
const offered = defineModel<string>("offered", { required: true });
const props = withDefaults(
  defineProps<{ currencies: string[]; labelledby?: string; describedby?: string; invalid?: boolean }>(),
  { labelledby: undefined, describedby: undefined, invalid: false },
);
const { t } = useI18n();
const ids = { name: useId(), one: useId(), choose: useId(), start: useId(), add: useId() };

const LISTED = 6;

const label = (code: string) => t("general.currencyOption", { name: t(`currencies.${code}`, 1), code });
const codes = computed(() =>
  offered.value
    .split(",")
    .map((c) => c.trim().toUpperCase())
    .filter(Boolean),
);
// The currencies offered, as the server would keep them: the starting one first, each once.
const offering = computed(() => [currency.value, ...codes.value.filter((c) => c !== currency.value)]);
const added = ref<string[]>([]);
const listed = computed(() => {
  const list = props.currencies.slice(0, LISTED);
  for (const code of [...offering.value, ...added.value]) {
    if (code && !list.includes(code)) {
      list.push(code);
    }
  }
  return list;
});
const rest = computed(() => props.currencies.filter((c) => !listed.value.includes(c)));

function offer(code: string, on: boolean): void {
  const others = offering.value.filter((c) => c !== code);
  offered.value = (on ? [...others, code] : others).join(",");
}

const adding = ref(false);
const addSelect = useTemplateRef<HTMLSelectElement>("addSelect");
async function startAdding(): Promise<void> {
  adding.value = true;
  await nextTick();
  addSelect.value?.focus();
}
function add(event: Event): void {
  const code = (event.target as HTMLSelectElement).value;
  if (code) {
    added.value = [...added.value, code];
    offer(code, true);
  }
  adding.value = false;
}
</script>

<template>
  <div class="d-grid gap-2" role="radiogroup" :aria-labelledby="labelledby" :aria-describedby="describedby">
    <div class="form-check">
      <input
        :id="ids.one"
        v-model="choose"
        class="form-check-input"
        type="radio"
        :name="ids.name"
        :value="false"
        :aria-describedby="`${ids.one}-help`"
      />
      <label class="form-check-label" :for="ids.one">{{ t("general.one") }}</label>
      <div :id="`${ids.one}-help`" class="form-text mt-0">{{ t("general.oneHelp") }}</div>
    </div>
    <div v-if="!choose" class="ps-4 bc-currency-one">
      <select
        v-model="currency"
        class="form-select"
        :class="{ 'is-invalid': invalid }"
        :aria-label="t('general.oneLabel')"
      >
        <option v-for="code in currencies" :key="code" :value="code">{{ label(code) }}</option>
      </select>
    </div>
    <div class="form-check">
      <input
        :id="ids.choose"
        v-model="choose"
        class="form-check-input"
        type="radio"
        :name="ids.name"
        :value="true"
        :aria-describedby="`${ids.choose}-help`"
      />
      <label class="form-check-label" :for="ids.choose">{{ t("general.choose") }}</label>
      <div :id="`${ids.choose}-help`" class="form-text mt-0">{{ t("general.chooseHelp") }}</div>
    </div>
    <div v-if="choose" class="ps-4">
      <div :id="ids.add" class="small fw-semibold mb-1">{{ t("general.offered") }}</div>
      <div class="d-grid gap-1" role="group" :aria-labelledby="ids.add">
        <div v-for="code in listed" :key="code" class="form-check">
          <input
            :id="`${ids.add}-${code}`"
            class="form-check-input"
            type="checkbox"
            :class="{ 'is-invalid': invalid }"
            :checked="offering.includes(code)"
            :disabled="code === currency"
            @change="offer(code, ($event.target as HTMLInputElement).checked)"
          />
          <label class="form-check-label" :for="`${ids.add}-${code}`">{{ label(code) }}</label>
          <div v-if="code === currency" class="form-text mt-0">{{ t("general.startsInIt") }}</div>
        </div>
      </div>
      <div v-if="rest.length" class="mt-2">
        <select
          v-if="adding"
          ref="addSelect"
          class="form-select form-select-sm bc-currency-add"
          :aria-label="t('general.addLabel')"
          @change="add"
          @blur="adding = false"
        >
          <option value="" selected disabled>{{ t("general.addLabel") }}</option>
          <option v-for="code in rest" :key="code" :value="code">{{ label(code) }}</option>
        </select>
        <button
          v-else
          type="button"
          class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
          @click="startAdding"
        >
          <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("general.add") }}
        </button>
      </div>
      <div class="mt-3 bc-currency-start">
        <label class="form-label" :for="ids.start">{{ t("general.startIn") }}</label>
        <select :id="ids.start" v-model="currency" class="form-select">
          <option v-for="code in offering" :key="code" :value="code">{{ label(code) }}</option>
        </select>
      </div>
    </div>
  </div>
</template>
