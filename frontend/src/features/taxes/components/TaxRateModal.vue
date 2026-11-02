<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { addRate, editRate, removeRate, type Rate, type TaxPage } from "@/features/taxes/api";

// Add a rate, and Edit of one: its name, its rate, and whether it is the default, the rate every customer's taxable
// lines take when tax is one rate everywhere. The first rate is the default, and the default stays it until another is
// made it, so the switch is fixed for both: once there is a rate, there is always a default. Edit also takes a rate off
// the list, once asked again: one that is not the default, or the default when it is the last. Each answers with the
// page as the change left it, which the page is told once the window has gone (saved).
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ rate: Rate | null; rates: Rate[] }>();
const emit = defineEmits<{ saved: [page: TaxPage, said: string, detail: string] }>();
const { t } = useI18n();
const ids = { name: useId(), rate: useId(), byDefault: useId(), byDefaultHelp: useId() };
const nameField = useTemplateRef<HTMLInputElement>("nameField");

const form = reactive({ name: "", rate: "", byDefault: false });
const busy = ref(false);
const removing = ref(false);
const error = reactive({ field: "", message: "" });
const fieldError = (field: string): string => (error.field === field ? error.message : "");

// The first rate added is the default whatever is asked, and the default stays it until another is made it.
const first = computed(() => !props.rate && props.rates.length === 0);
const fixed = computed(() => first.value || props.rate?.default === true);
const canRemove = computed(() => !!props.rate && (!props.rate.default || props.rates.length === 1));
const last = computed(() => props.rate?.default === true && props.rates.length === 1);

watch(open, (now) => {
  if (!now) {
    return;
  }
  const r = props.rate;
  Object.assign(form, { name: r?.name ?? "", rate: r?.rate ?? "", byDefault: r ? r.default : first.value });
  Object.assign(error, { field: "", message: "" });
  removing.value = false;
});

const title = computed(() => (props.rate ? t("taxes.editRate", { name: props.rate.name }) : t("taxes.addRate")));
const help = computed(() => {
  if (first.value) {
    return t("taxes.firstDefault");
  }
  return props.rate?.default ? t("taxes.staysDefault") : t("taxes.makeDefaultHelp");
});

// What the change answered, kept until the window has gone.
let answer: { page: TaxPage; said: string; detail: string } | null = null;

async function send(change: () => Promise<TaxPage>, said: string, detail = ""): Promise<void> {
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
  const r = props.rate;
  if (busy.value) {
    return;
  }
  if (removing.value && r) {
    void send(
      () => removeRate(r.id),
      t("taxes.rateRemoved", { name: r.name }),
      last.value ? t("taxes.rateRemovedLast") : "",
    );
    return;
  }
  const sent = { name: form.name.trim(), rate: form.rate.trim().replace(/%$/, "").trim(), default: form.byDefault };
  if (r) {
    void send(() => editRate(r.id, sent), t("taxes.rateSaved", { name: sent.name }));
    return;
  }
  void send(() => addRate(sent), t("taxes.rateAdded", { name: sent.name }));
}

function closed(): void {
  if (answer) {
    emit("saved", answer.page, answer.said, answer.detail);
    answer = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="save" @shown="nameField?.focus()" @closed="closed">
    <div
      v-if="error.message && !['name', 'rate', 'default'].includes(error.field)"
      class="alert alert-danger"
      role="alert"
    >
      {{ error.message }}
    </div>
    <div v-if="removing && rate" class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="alert">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("taxes.removeRateAsk", { name: rate.name }) }}</b>
        {{ last ? t("taxes.removeLastMore") : t("taxes.removeRateMore") }}
      </div>
    </div>
    <template v-else>
      <div class="row g-3">
        <div class="col-sm-7">
          <label class="form-label" :for="ids.name">{{ t("taxes.name") }}</label>
          <input
            :id="ids.name"
            ref="nameField"
            v-model="form.name"
            class="form-control"
            :class="{ 'is-invalid': fieldError('name') }"
            :placeholder="t('taxes.namePlaceholder')"
            autocomplete="off"
            required
          />
          <div v-if="fieldError('name')" class="invalid-feedback">{{ fieldError("name") }}</div>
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
        <div class="col-12">
          <div class="form-check form-switch">
            <input
              :id="ids.byDefault"
              v-model="form.byDefault"
              class="form-check-input"
              type="checkbox"
              role="switch"
              :disabled="fixed"
              :aria-describedby="ids.byDefaultHelp"
            />
            <label class="form-check-label" :for="ids.byDefault">{{ t("taxes.makeDefault") }}</label>
            <div :id="ids.byDefaultHelp" class="form-text mt-0">{{ help }}</div>
          </div>
          <div v-if="fieldError('default')" class="invalid-feedback d-block">{{ fieldError("default") }}</div>
        </div>
      </div>
      <div class="alert alert-info d-flex gap-2 align-items-start mt-3 mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("taxes.rateNote") }}</div>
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
          v-if="canRemove"
          type="button"
          class="btn btn-outline-danger me-auto"
          :disabled="busy"
          @click="removing = true"
        >
          {{ t("taxes.takeOff") }}
        </button>
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
        <button type="submit" class="btn btn-primary" :disabled="busy">
          {{ rate ? t("taxes.save") : t("taxes.addRateSubmit") }}
        </button>
      </template>
    </template>
  </BaseModal>
</template>
