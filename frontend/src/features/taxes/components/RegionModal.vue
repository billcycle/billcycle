<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import { caProvinces, usStates } from "@/content/places";
import { CHECKED_ON, standardTaxes } from "@/content/standardTaxes";
import {
  addRegion,
  editRegion,
  removeRegion,
  type Local,
  type Region,
  type TaxForm,
  type TaxPage,
} from "@/features/taxes/api";
import PlaceTaxes from "@/features/taxes/components/PlaceTaxes.vue";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { calendarDay } from "@/utils/dates";

// Add a state or region, or a country, and Edit of a place listed: where it is and its rate from today (added only: a
// listed place's rate changes from a day, with Change), its registration number, and the rates a state's towns add.
// Edit also takes the place off, once asked again. Each answers with the page as the change left it, which the page is
// told once the window has gone (saved), with what to tell the person; until then the window goes on showing what was
// typed. A field the server refuses is marked, with why; a town's and a tax's by its place in the list.
//
// A state has one sales tax, which its towns may add to, as drawn. Any other country is listed whole, or one of its
// regions is, with each tax charged there by name (PlaceTaxes), which start as its standard rates where they are known,
// said to be checked. Choosing another country starts them afresh; another province does while they are as they were
// filled in. Towns alone have rates of their own, an address saying its town and not its county, so the drawing's Add a
// town or county is Add a town. states is whether a place being added starts as a state of the United States.
//
// A country of the European Union is charged its VAT with the others (TaxEU), so only a region of one is added here. Any
// place outside the United States may leave its taxes to a customer with a Tax ID (the reverse charge), as the European
// Union's section does by itself.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ region: Region | null; page: TaxPage; states: boolean }>();
const emit = defineEmits<{ saved: [page: TaxPage, said: string, detail: string] }>();
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const { t } = useI18n();
const words = useTaxWords();
const ids = {
  country: useId(),
  state: useId(),
  stateHelp: useId(),
  rate: useId(),
  registration: useId(),
  localsHelp: useId(),
  reverse: useId(),
};
const countryField = useTemplateRef<HTMLSelectElement>("countryField");
const stateField = useTemplateRef<HTMLSelectElement>("stateField");
const registrationField = useTemplateRef<HTMLInputElement>("registrationField");

const blank = (): TaxForm => ({ name: "", rate: "", registration: "" });
const empty = () => ({ country: "US", region: "", taxes: [blank()], locals: [] as Local[], reverse: false });
const form = reactive(empty());
const inStates = computed(() => form.country === "US");
// A state's one tax, whose rate and number the form asks for by themselves.
const salesTax = computed(() => form.taxes[0]!);
const busy = ref(false);
const removing = ref(false);
const error = reactive({ field: "", message: "" });
const fieldError = (field: string): string => (error.field === field ? error.message : "");
// The fields a refusal can name here; any other is said over the form.
const named = (field: string): boolean =>
  ["country", "region", "locals", ...(inStates.value ? [] : ["taxes"])].includes(field) ||
  /^(locals\.\d+\.(town|rate)|taxes\.\d+\.(name|rate|registration))$/.test(field);

const byName = (a: { name: string }, b: { name: string }): number => a.name.localeCompare(b.name);
const isListed = (country: string, region: string): boolean =>
  props.page.regions.some((r) => r.country === country && r.region === region);
// How many customers are in a place that is not listed: in one state or province, or in a whole country.
const customersIn = (country: string, region: string): number =>
  props.page.elsewhere.places
    .filter((p) => p.country === country && (!region || p.region === region))
    .reduce((sum, p) => sum + p.customers, 0);

const countries = computed(() =>
  props.page.countries.map((code) => ({ code, name: words.country(code) })).sort(byName),
);
const inEU = (code: string): boolean => props.page.eu.countries.some((c) => c.country === code);
const partOnly = computed(() => inEU(form.country));
// The states of the United States not listed yet, by name, or Canada's provinces, after the whole of Canada; none for
// any other country, whose region is typed.
const regions = computed(() => {
  const codes: readonly string[] = inStates.value ? usStates : form.country === "CA" ? caProvinces : [];
  const each = codes.map((code) => ({ code, name: words.place(form.country, code) })).sort(byName);
  const whole = { code: "", name: t("taxes.allOf", { country: words.country(form.country) }) };
  return (inStates.value ? each : [whole, ...each]).filter((r) => !isListed(form.country, r.code));
});
// The one with the most customers of those is chosen at first, as the likeliest to be meant.
const busiest = (): string =>
  regions.value.reduce(
    (best, r) => (customersIn(form.country, r.code) > customersIn(form.country, best) ? r.code : best),
    regions.value[0]?.code ?? "",
  );
// The other country with the most customers nobody taxes, where Add a country starts, "" for none.
const busiestAbroad = (): string =>
  props.page.elsewhere.places
    .filter((p) => p.country !== "US" && !inEU(p.country))
    .map((p) => p.country)
    .reduce((best, code) => (best && customersIn(best, "") >= customersIn(code, "") ? best : code), "");

// The taxes as they were filled in, which say so until something is typed over them.
const filled = ref("");
const rates = (): string => JSON.stringify(form.taxes.map((x) => [x.name, x.rate]));
const known = computed(() => filled.value !== "" && filled.value === rates());
function fill(): void {
  const standard = standardTaxes(form.country, form.region);
  form.taxes =
    standard.length > 0 ? standard.map((x) => ({ ...blank(), ...x, rate: words.rateTyped(x.rate) })) : [blank()];
  filled.value = standard.length > 0 ? rates() : "";
}

// Each country starts afresh, at the likeliest of its states, or as a whole.
const country = computed({
  get: () => form.country,
  set: (code: string) => {
    Object.assign(form, empty(), { country: code });
    form.region = inStates.value ? busiest() : (regions.value[0]?.code ?? "");
    fill();
    Object.assign(error, { field: "", message: "" });
  },
});
// Another province brings its own taxes, unless those there were typed or changed.
const province = computed({
  get: () => form.region,
  set: (code: string) => {
    form.region = code;
    if (known.value) {
      fill();
    }
  },
});

// Each time it opens it starts from the place being edited, or afresh.
watch(open, (now) => {
  if (!now) {
    return;
  }
  const r = props.region;
  if (r) {
    Object.assign(form, {
      country: r.country,
      region: r.region,
      taxes: r.taxes.map((x) => ({
        id: x.id,
        name: x.name,
        rate: words.rateTyped(x.rate),
        registration: x.registration,
      })),
      locals: r.locals.map((l) => ({ ...l, rate: words.rateTyped(l.rate) })),
      reverse: r.reverse_charge,
    });
    filled.value = "";
  } else {
    country.value = props.states ? "US" : busiestAbroad();
  }
  Object.assign(error, { field: "", message: "" });
  removing.value = false;
});

const place = computed(() => words.listed(form.country, form.region.trim()));
const title = computed(() => {
  if (props.region) {
    return t("taxes.editRegion", { state: place.value });
  }
  return inStates.value ? t("taxes.addRegion") : t("taxes.addCountry");
});
const submitSaid = computed(() => {
  if (props.region) {
    return t("taxes.save");
  }
  return inStates.value ? t("taxes.addState") : form.region.trim() ? t("taxes.addOneRegion") : t("taxes.addOneCountry");
});
const note = computed(() => {
  if (!props.region) {
    return t("taxes.addNote");
  }
  return inStates.value ? t("taxes.editNote") : t("taxes.editPlaceNote");
});
// What a customer in a region taken off pays then: its country's taxes, where the country is listed, or none.
const countryLeft = computed(() => form.region !== "" && !inStates.value && isListed(form.country, ""));

function addTown(): void {
  form.locals.push({ town: "", rate: "" });
}
function takeOff(i: number): void {
  form.locals.splice(i, 1);
  forget("locals.");
}
// A refusal of a town or a tax names it by its place, which taking one off moves: what it said no longer fits.
function forget(which: string): void {
  if (error.field.startsWith(which)) {
    Object.assign(error, { field: "", message: "" });
  }
}

async function send(change: () => Promise<TaxPage>, said: string, detail: string): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    handOn("saved", await change(), said, detail);
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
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
  const locals = form.locals.map((l) => ({ town: l.town.trim(), rate: words.rateRead(l.rate) }));
  const taxes = form.taxes.map((x) => ({
    ...x,
    name: x.name.trim(),
    rate: words.rateRead(x.rate),
    registration: x.registration.trim(),
  }));
  const state = place.value;
  const r = props.region;
  const reverse_charge = form.reverse;
  if (r) {
    void send(() => editRegion(r.id, { taxes, locals, reverse_charge }), t("taxes.regionSaved", { state }), "");
    return;
  }
  void send(
    () => addRegion({ country: form.country, region: form.region.trim(), taxes, locals, reverse_charge }),
    t("taxes.regionAdded", { state }),
    inStates.value ? t("taxes.regionAddedMore") : t("taxes.placeAddedMore"),
  );
}

function remove(): void {
  const r = props.region!;
  const more = inStates.value ? "region" : countryLeft.value ? "part" : "place";
  void send(
    () => removeRegion(r.id),
    t("taxes.regionRemoved", { state: place.value }),
    t(`taxes.${more}RemovedMore`, { country: words.country(r.country) }),
  );
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="title"
    @submit="save"
    @shown="(region ? registrationField : states ? stateField : countryField)?.focus()"
    @closed="closed"
  >
    <div v-if="error.message && !named(error.field)" class="alert alert-danger" role="alert">{{ error.message }}</div>
    <div v-if="removing && region" class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="alert">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("taxes.removeAsk", { state: place }) }}</b>
        {{
          inStates
            ? t("taxes.removeMore")
            : countryLeft
              ? t("taxes.removePartMore", { country: words.country(region.country) })
              : t("taxes.removePlaceMore")
        }}
      </div>
    </div>
    <template v-else>
      <div class="row g-3">
        <template v-if="!region">
          <div class="col-sm-6">
            <label class="form-label" :for="ids.country">{{ t("taxes.country") }}</label>
            <select
              :id="ids.country"
              ref="countryField"
              v-model="country"
              class="form-select"
              :class="{ 'is-invalid': fieldError('country') }"
              required
            >
              <option v-if="!form.country" value="" disabled>{{ t("taxes.chooseCountry") }}</option>
              <option v-for="c in countries" :key="c.code" :value="c.code">{{ c.name }}</option>
            </select>
            <div v-if="fieldError('country')" class="invalid-feedback">{{ fieldError("country") }}</div>
          </div>
          <div class="col-sm-6">
            <label class="form-label" :for="ids.state">
              {{ inStates ? t("taxes.state") : form.country === "CA" ? t("taxes.province") : t("taxes.region") }}
              <span v-if="!inStates && form.country !== 'CA' && !partOnly" class="text-body-secondary">{{
                t("taxes.regionOptional")
              }}</span>
            </label>
            <select
              v-if="inStates || form.country === 'CA'"
              :id="ids.state"
              ref="stateField"
              v-model="province"
              class="form-select"
              :class="{ 'is-invalid': fieldError('region') }"
              :aria-describedby="ids.stateHelp"
              required
            >
              <option v-for="s in regions" :key="s.code" :value="s.code">{{ s.name }}</option>
            </select>
            <input
              v-else
              :id="ids.state"
              v-model="form.region"
              class="form-control"
              :class="{ 'is-invalid': fieldError('region') }"
              :aria-describedby="ids.stateHelp"
              autocomplete="off"
              :required="partOnly"
            />
            <div v-if="fieldError('region')" class="invalid-feedback">{{ fieldError("region") }}</div>
            <div :id="ids.stateHelp" class="form-text">
              {{
                inStates || form.country === "CA"
                  ? t("taxes.thereNow", customersIn(form.country, form.region))
                  : partOnly
                    ? t("taxes.euRegionHelp", { country: words.country(form.country) })
                    : t("taxes.regionHelp")
              }}
            </div>
          </div>
        </template>
        <PlaceTaxes v-if="!inStates" v-model="form.taxes" :said="fieldError" @taken-off="forget('taxes.')">
          <div v-if="known" class="form-text">{{ t("taxes.filledIn", { date: calendarDay(CHECKED_ON, "") }) }}</div>
          <div v-if="region" class="form-text">{{ t("taxes.rateByChange") }}</div>
        </PlaceTaxes>
        <template v-else>
          <div v-if="!region" class="col-sm-5">
            <label class="form-label" :for="ids.rate">{{ t("taxes.rate") }}</label>
            <div class="input-group" :class="{ 'has-validation': fieldError('taxes.0.rate') }">
              <input
                :id="ids.rate"
                v-model="salesTax.rate"
                class="form-control text-end"
                :class="{ 'is-invalid': fieldError('taxes.0.rate') }"
                inputmode="decimal"
                :placeholder="words.rateTyped('0.000')"
                autocomplete="off"
                required
              />
              <span class="input-group-text">%</span>
              <div v-if="fieldError('taxes.0.rate')" class="invalid-feedback">{{ fieldError("taxes.0.rate") }}</div>
            </div>
          </div>
          <div :class="region ? 'col-12' : 'col-sm-7'">
            <label class="form-label" :for="ids.registration">{{ t("taxes.registrationNumber") }}</label>
            <input
              :id="ids.registration"
              ref="registrationField"
              v-model="salesTax.registration"
              class="form-control"
              :class="{ 'is-invalid': fieldError('taxes.0.registration') }"
              :placeholder="t('taxes.registrationPlaceholder')"
              autocomplete="off"
            />
            <div v-if="fieldError('taxes.0.registration')" class="invalid-feedback">
              {{ fieldError("taxes.0.registration") }}
            </div>
          </div>
        </template>
        <div v-if="inStates" class="col-12" role="group" :aria-labelledby="`${ids.localsHelp}-label`">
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
                  :placeholder="words.rateTyped('0.000')"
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
        <div v-else class="col-12">
          <div class="form-check form-switch mb-0">
            <input
              :id="ids.reverse"
              v-model="form.reverse"
              class="form-check-input"
              type="checkbox"
              role="switch"
              :aria-describedby="`${ids.reverse}-help`"
            />
            <label class="form-check-label" :for="ids.reverse">{{ t("taxes.reverse") }}</label>
          </div>
          <div :id="`${ids.reverse}-help`" class="form-text">{{ t("taxes.reverseHelp") }}</div>
        </div>
      </div>
      <div class="alert alert-info d-flex gap-2 align-items-start mt-3 mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ note }}</div>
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
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="busy || !form.country || ((inStates || partOnly) && !form.region.trim())"
        >
          {{ submitSaid }}
        </button>
      </template>
    </template>
  </BaseModal>
</template>
