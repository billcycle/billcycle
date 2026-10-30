<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { voidCreditNote, type CreditNote } from "@/features/credit-notes/api";

// Voiding a credit note, in a window like an invoice's: what voiding takes back and that it cannot be undone, and its
// number typed to be sure, which Void credit note waits for. What the server refuses is said under the field while it
// still holds what was refused, and anything else under it. Once voided, the window closes, and only then says so
// (voided), with the credit note as it now is.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ number: string; left: string }>();
const emit = defineEmits<{ voided: [note: CreditNote] }>();
const { t } = useI18n();
const id = useId();

const form = reactive({ confirm: "" });
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: CreditNote | null = null;

const standing = computed(() => {
  const r = refusal.value;
  return r && (r.field !== "confirm" || form.confirm === r.seen) ? r : null;
});
const fieldError = computed(() => (standing.value?.field === "confirm" ? standing.value.message : ""));
const formError = computed(() => (standing.value && standing.value.field !== "confirm" ? standing.value.message : ""));
const typed = computed(() => form.confirm.trim() === props.number);

// Each time it opens, the window starts empty.
watch(open, (now) => {
  if (now) {
    form.confirm = "";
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
    done = await voidCreditNote(props.number, form.confirm);
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the credit note was being voided: it was voided all the same, and the page shows it so now.
      closed();
    }
  } catch (e) {
    refusal.value = { field: refusedField(e), message: errorMessage(e), seen: form.confirm };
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
  <BaseModal v-model:open="open" :title="t('creditNotes.voiding.title', { number })" @submit="submit" @closed="closed">
    <p>{{ t("creditNotes.voiding.body", { amount: left }) }}</p>
    <div class="mb-0">
      <I18nT keypath="creditNotes.voiding.confirm" tag="label" class="form-label" :for="id" scope="global">
        <template #number
          ><b>{{ number }}</b></template
        >
      </I18nT>
      <input
        :id="id"
        v-model="form.confirm"
        class="form-control"
        :class="{ 'is-invalid': fieldError }"
        :placeholder="number"
        autocomplete="off"
        spellcheck="false"
      />
      <div v-if="fieldError" class="invalid-feedback">{{ fieldError }}</div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("creditNotes.voiding.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="!typed || busy">
        {{ t("creditNotes.voiding.void") }}
      </button>
    </template>
  </BaseModal>
</template>
