<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";
import { useI18n } from "vue-i18n";

import type { TaxForm } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";

// The taxes of a place in another country, in Add a country and Edit: each with its name, as documents print it, its
// rate and the number the business is registered under for it. A place charges one or several, as Quebec charges the
// GST and the QST, so another can be added, and any but the last taken off. A listed tax's rate is shown and not
// changed: it changes from a day, with Change. A refusal names a tax by its place in the list (said).
const taxes = defineModel<TaxForm[]>({ required: true });
defineProps<{ said: (field: string) => string }>();
const emit = defineEmits<{ takenOff: [] }>();
const { t } = useI18n();
const words = useTaxWords();
const id = useId();

// The most taxes a place can list, as the server has it (services/taxes).
const MOST = 5;

function add(): void {
  taxes.value = [...taxes.value, { name: "", rate: "", registration: "" }];
}
function takeOff(i: number): void {
  taxes.value = taxes.value.filter((_, at) => at !== i);
  emit("takenOff");
}
</script>

<template>
  <div class="col-12">
    <div
      v-for="(x, i) in taxes"
      :key="i"
      class="mb-3"
      :class="{ 'border-top pt-3': i > 0 }"
      role="group"
      :aria-label="t('taxes.taxNumbered', { n: i + 1 })"
    >
      <div class="row g-3">
        <div class="col">
          <label class="form-label" :for="`${id}-name-${i}`">{{ t("taxes.tax") }}</label>
          <input
            :id="`${id}-name-${i}`"
            v-model="x.name"
            class="form-control"
            :class="{ 'is-invalid': said(`taxes.${i}.name`) }"
            :placeholder="t('taxes.taxPlaceholder')"
            autocomplete="off"
            required
          />
          <div v-if="said(`taxes.${i}.name`)" class="invalid-feedback">{{ said(`taxes.${i}.name`) }}</div>
        </div>
        <div class="col-5 col-sm-4">
          <label class="form-label" :for="`${id}-rate-${i}`">{{ t("taxes.rate") }}</label>
          <div class="input-group" :class="{ 'has-validation': said(`taxes.${i}.rate`) }">
            <input
              :id="`${id}-rate-${i}`"
              v-model="x.rate"
              class="form-control text-end"
              :class="{ 'is-invalid': said(`taxes.${i}.rate`) }"
              inputmode="decimal"
              :placeholder="words.rateTyped('0.000')"
              autocomplete="off"
              :disabled="!!x.id"
              required
            />
            <span class="input-group-text">%</span>
            <div v-if="said(`taxes.${i}.rate`)" class="invalid-feedback">{{ said(`taxes.${i}.rate`) }}</div>
          </div>
        </div>
        <div v-if="taxes.length > 1" class="col-auto align-self-end">
          <button
            type="button"
            class="btn btn-outline-secondary"
            :aria-label="t('taxes.takeOffTax', { tax: x.name.trim() || t('taxes.taxNumbered', { n: i + 1 }) })"
            @click="takeOff(i)"
          >
            <i class="bi bi-x-lg" aria-hidden="true"></i>
          </button>
        </div>
        <div class="col-12">
          <label class="form-label" :for="`${id}-number-${i}`">{{ t("taxes.registrationNumber") }}</label>
          <input
            :id="`${id}-number-${i}`"
            v-model="x.registration"
            class="form-control"
            :class="{ 'is-invalid': said(`taxes.${i}.registration`) }"
            :placeholder="t('taxes.numberPlaceholder')"
            autocomplete="off"
          />
          <div v-if="said(`taxes.${i}.registration`)" class="invalid-feedback">
            {{ said(`taxes.${i}.registration`) }}
          </div>
        </div>
      </div>
    </div>
    <button
      v-if="taxes.length < MOST"
      type="button"
      class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
      @click="add"
    >
      <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("taxes.addTax") }}
    </button>
    <div v-if="said('taxes')" class="invalid-feedback d-block">{{ said("taxes") }}</div>
    <slot />
  </div>
</template>
