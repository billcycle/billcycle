<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { usStates } from "@/content/places";
import { addRegion, editRegion, removeRegion, type Local, type Region, type TaxPage } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";

// Add a state or region, and Edit of a state listed: the state and its rate from today (added only: a listed state's
// rate changes from a day, with Change), its registration number, and the rates its towns add. Edit also takes the
// state off, once asked again. Each answers with the page as the change left it, which the page is told once the window
// has gone (saved), with what to tell the person; until then the window goes on showing what was typed. A field the
// server refuses is marked, with why; a town's by its place in the list.
//
// Only states of the United States can be listed, so the country is shown and not chosen. Towns alone have rates of
// their own, an address saying its town and not its county, so the drawing's Add a town or county is Add a town.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ region: Region | null; page: TaxPage }>();
const emit = defineEmits<{ saved: [page: TaxPage, said: string, detail: string] }>();
const { t } = useI18n();
const words = useTaxWords();
const ids = {
  country: useId(),
  state: useId(),
  stateHelp: useId(),
  rate: useId(),
  registration: useId(),
  localsHelp: useId(),
};
const stateField = useTemplateRef<HTMLSelectElement>("stateField");
const registrationField = useTemplateRef<HTMLInputElement>("registrationField");

const empty = () => ({ region: "", rate: "", registration: "", locals: [] as Local[] });
const form = reactive(empty());
const busy = ref(false);
const removing = ref(false);
const error = reactive({ field: "", message: "" });
const fieldError = (field: string): string => (error.field === field ? error.message : "");
// The fields a refusal can name here; any other is said over the form.
const named = (field: string): boolean =>
  ["region", "rate", "registration", "locals"].includes(field) || /^locals\.\d+\.(town|rate)$/.test(field);

// The states not listed yet, by name. The one with the most customers is chosen at first, as the likeliest to be meant.
const unlisted = computed(() =>
  usStates
    .filter((code) => !props.page.regions.some((r) => r.country === "US" && r.region === code))
    .map((code) => ({ code, name: words.state(code) }))
    .sort((a, b) => a.name.localeCompare(b.name)),
);
const customersIn = (code: string): number =>
  props.page.elsewhere.places.find((p) => p.country === "US" && p.region === code)?.customers ?? 0;
const busiest = (): string =>
  unlisted.value.reduce(
    (best, s) => (customersIn(s.code) > customersIn(best) ? s.code : best),
    unlisted.value[0]?.code ?? "",
  );

// Each time it opens it starts from the state being edited, or afresh.
watch(open, (now) => {
  if (!now) {
    return;
  }
  const r = props.region;
  Object.assign(form, empty(), {
    region: r ? r.region : busiest(),
    registration: r?.registration ?? "",
    locals: r ? r.locals.map((l) => ({ ...l })) : [],
  });
  Object.assign(error, { field: "", message: "" });
  removing.value = false;
});

const title = computed(() =>
  props.region ? t("taxes.editRegion", { state: words.state(props.region.region) }) : t("taxes.addRegion"),
);

function addTown(): void {
  form.locals.push({ town: "", rate: "" });
}
function takeOff(i: number): void {
  form.locals.splice(i, 1);
  // A refusal of a town names it by its place, which taking one off moves: what it said no longer fits.
  if (error.field.startsWith("locals.")) {
    Object.assign(error, { field: "", message: "" });
  }
}

// What the change answered, kept until the window has gone.
let answer: { page: TaxPage; said: string; detail: string } | null = null;

async function send(change: () => Promise<TaxPage>, said: string, detail: string): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    answer = { page: await change(), said, detail };
    if (open.value) {
      open.value = false;
    } else {
      // Closed before the answer came: the change was made all the same, and the page shows it now.
      closed();
    }
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

function save(): void {
  if (busy.value) {
    return;
  }
  if (removing.value) {
    remove();
    return;
  }
  const locals = form.locals.map((l) => ({ town: l.town.trim(), rate: l.rate.trim() }));
  const r = props.region;
  if (r) {
    const state = words.state(r.region);
    void send(
      () => editRegion(r.id, { registration: form.registration.trim(), locals }),
      t("taxes.regionSaved", { state }),
      "",
    );
    return;
  }
  const state = words.state(form.region);
  void send(
    () =>
      addRegion({
        country: "US",
        region: form.region,
        rate: form.rate.trim(),
        registration: form.registration.trim(),
        locals,
      }),
    t("taxes.regionAdded", { state }),
    t("taxes.regionAddedMore"),
  );
}

function remove(): void {
  const r = props.region!;
  void send(
    () => removeRegion(r.id),
    t("taxes.regionRemoved", { state: words.state(r.region) }),
    t("taxes.regionRemovedMore"),
  );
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
    :title="title"
    @submit="save"
    @shown="(region ? registrationField : stateField)?.focus()"
    @closed="closed"
  >
    <div v-if="error.message && !named(error.field)" class="alert alert-danger" role="alert">{{ error.message }}</div>
    <div v-if="removing && region" class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="alert">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("taxes.removeAsk", { state: words.state(region.region) }) }}</b>
        {{ t("taxes.removeMore") }}
      </div>
    </div>
    <template v-else>
      <div class="row g-3">
        <template v-if="!region">
          <div class="col-sm-6">
            <label class="form-label" :for="ids.country">{{ t("taxes.country") }}</label>
            <select :id="ids.country" class="form-select" disabled>
              <option>{{ words.country("US") }}</option>
            </select>
          </div>
          <div class="col-sm-6">
            <label class="form-label" :for="ids.state">{{ t("taxes.state") }}</label>
            <select
              :id="ids.state"
              ref="stateField"
              v-model="form.region"
              class="form-select"
              :class="{ 'is-invalid': fieldError('region') }"
              :aria-describedby="ids.stateHelp"
              required
            >
              <option v-for="s in unlisted" :key="s.code" :value="s.code">{{ s.name }}</option>
            </select>
            <div v-if="fieldError('region')" class="invalid-feedback">{{ fieldError("region") }}</div>
            <div :id="ids.stateHelp" class="form-text">{{ t("taxes.thereNow", customersIn(form.region)) }}</div>
          </div>
          <div class="col-sm-5">
            <label class="form-label" :for="ids.rate">{{ t("taxes.rate") }}</label>
            <div class="input-group" :class="{ 'has-validation': fieldError('rate') }">
              <input
                :id="ids.rate"
                v-model="form.rate"
                class="form-control text-end"
                :class="{ 'is-invalid': fieldError('rate') }"
                inputmode="decimal"
                placeholder="0.000"
                autocomplete="off"
                required
              />
              <span class="input-group-text">%</span>
              <div v-if="fieldError('rate')" class="invalid-feedback">{{ fieldError("rate") }}</div>
            </div>
          </div>
        </template>
        <div :class="region ? 'col-12' : 'col-sm-7'">
          <label class="form-label" :for="ids.registration">{{ t("taxes.registrationNumber") }}</label>
          <input
            :id="ids.registration"
            ref="registrationField"
            v-model="form.registration"
            class="form-control"
            :class="{ 'is-invalid': fieldError('registration') }"
            :placeholder="t('taxes.registrationPlaceholder')"
            autocomplete="off"
          />
          <div v-if="fieldError('registration')" class="invalid-feedback">{{ fieldError("registration") }}</div>
        </div>
        <div class="col-12" role="group" :aria-labelledby="`${ids.localsHelp}-label`">
          <div :id="`${ids.localsHelp}-label`" class="form-label">{{ t("taxes.localRates") }}</div>
          <div
            v-for="(l, i) in form.locals"
            :key="i"
            class="row g-2 align-items-start mb-2"
            role="group"
            :aria-label="t('taxes.localRate', { n: i + 1 })"
          >
            <div class="col">
              <input
                v-model="l.town"
                class="form-control"
                :class="{ 'is-invalid': fieldError(`locals.${i}.town`) }"
                :placeholder="t('taxes.town')"
                :aria-label="t('taxes.town')"
                autocomplete="off"
              />
              <div v-if="fieldError(`locals.${i}.town`)" class="invalid-feedback">
                {{ fieldError(`locals.${i}.town`) }}
              </div>
            </div>
            <div class="col-5 col-sm-4">
              <div class="input-group" :class="{ 'has-validation': fieldError(`locals.${i}.rate`) }">
                <input
                  v-model="l.rate"
                  class="form-control text-end"
                  :class="{ 'is-invalid': fieldError(`locals.${i}.rate`) }"
                  inputmode="decimal"
                  placeholder="0.000"
                  :aria-label="t('taxes.rate')"
                  autocomplete="off"
                />
                <span class="input-group-text">%</span>
                <div v-if="fieldError(`locals.${i}.rate`)" class="invalid-feedback">
                  {{ fieldError(`locals.${i}.rate`) }}
                </div>
              </div>
            </div>
            <div class="col-auto">
              <button
                type="button"
                class="btn btn-outline-secondary"
                :aria-label="t('taxes.takeOffTown', { town: l.town.trim() || t('taxes.localRate', { n: i + 1 }) })"
                @click="takeOff(i)"
              >
                <i class="bi bi-x-lg" aria-hidden="true"></i>
              </button>
            </div>
          </div>
          <button
            type="button"
            class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
            :aria-describedby="ids.localsHelp"
            @click="addTown"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("taxes.addTown") }}
          </button>
          <div v-if="fieldError('locals')" class="invalid-feedback d-block">{{ fieldError("locals") }}</div>
          <div :id="ids.localsHelp" class="form-text">{{ t("taxes.localRatesHelp") }}</div>
        </div>
      </div>
      <div class="alert alert-info d-flex gap-2 align-items-start mt-3 mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ region ? t("taxes.editNote") : t("taxes.addNote") }}</div>
      </div>
    </template>
    <template #footer>
      <template v-if="removing">
        <button type="button" class="btn btn-outline-secondary" :disabled="busy" @click="removing = false">
          {{ t("taxes.keepIt") }}
        </button>
        <button type="submit" class="btn btn-danger" :disabled="busy">{{ t("taxes.takeItOff") }}</button>
      </template>
      <template v-else>
        <button
          v-if="region"
          type="button"
          class="btn btn-outline-danger me-auto"
          :disabled="busy"
          @click="removing = true"
        >
          {{ t("taxes.takeOff") }}
        </button>
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
        <button type="submit" class="btn btn-primary" :disabled="busy || (!region && !form.region)">
          {{ region ? t("taxes.save") : t("taxes.addState") }}
        </button>
      </template>
    </template>
  </BaseModal>
</template>
