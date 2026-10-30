<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { voidInvoice, type Sent } from "@/features/invoices/api";

// Voiding an invoice, in the drawing's window: what voiding does and that it cannot be undone, why, kept with the
// invoice, and its number typed to be sure, which Void invoice waits for. What the server refuses is said under the
// field it names until that field is changed, and anything else under the fields. Once voided, the window closes, and
// only then says so (voided), with the invoice as it now is.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ number: string }>();
const emit = defineEmits<{ voided: [invoice: Sent] }>();
const { t } = useI18n();
const ids = { why: useId(), confirm: useId() };

const form = reactive({ reason: "", confirm: "" });
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: Sent | null = null;

const held = (field: string): string => (field === "reason" ? form.reason : field === "confirm" ? form.confirm : "");
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() =>
  standing.value && standing.value.field !== "reason" && standing.value.field !== "confirm"
    ? standing.value.message
    : "",
);
const typed = computed(() => form.confirm.trim() === props.number);

// Each time it opens, the window starts empty.
watch(open, (now) => {
  if (now) {
    Object.assign(form, { reason: "", confirm: "" });
    refusal.value = null;
    done = null;
  }
});

async function submit(): Promise<void> {
  if (busy.value || !typed.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    done = await voidInvoice(props.number, { reason: form.reason, confirm: form.confirm });
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the invoice was being voided: it was voided all the same, and the page shows it so now.
      closed();
    }
  } catch (e) {
    const field = refusedField(e);
    refusal.value = { field, message: errorMessage(e), seen: held(field) };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("voided", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('invoices.voiding.title', { number })" @submit="submit" @closed="closed">
    <p>{{ t("invoices.voiding.body") }}</p>
    <div class="mb-3">
      <label class="form-label" :for="ids.why">{{ t("invoices.voiding.why") }}</label>
      <textarea
        :id="ids.why"
        v-model="form.reason"
        class="form-control"
        :class="{ 'is-invalid': fieldError('reason') }"
        rows="2"
        :placeholder="t('invoices.voiding.whyPlaceholder')"
      ></textarea>
      <div v-if="fieldError('reason')" class="invalid-feedback">{{ fieldError("reason") }}</div>
    </div>
    <div class="mb-0">
      <I18nT keypath="invoices.voiding.confirm" tag="label" class="form-label" :for="ids.confirm" scope="global">
        <template #number
          ><b>{{ number }}</b></template
        >
      </I18nT>
      <input
        :id="ids.confirm"
        v-model="form.confirm"
        class="form-control"
        :class="{ 'is-invalid': fieldError('confirm') }"
        :placeholder="number"
        autocomplete="off"
        spellcheck="false"
      />
      <div v-if="fieldError('confirm')" class="invalid-feedback">{{ fieldError("confirm") }}</div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("invoices.voiding.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="!typed || busy">{{ t("invoices.voiding.void") }}</button>
    </template>
  </BaseModal>
</template>
