<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { resend, type EmailRecord } from "@/features/emails/api";

// Resending a failed invoice email, in the drawing's window: where it failed, then the address to send the invoice to,
// which starts as the one that failed, so that sending it there again takes one click and another address is typed over
// it. While the failed address is one the customer's invoices go to (billing), the new one can take its place there; the
// box waits for an address other than the failed one, as putting an address in its own place changes nothing. What the
// server refuses is said under the field it names until that field is changed, and anything else under the fields.
// Once sent, the window closes, and only then says so (resent), with the failed email's record as it now is and the
// address it went to.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ record: EmailRecord }>();
const emit = defineEmits<{ resent: [record: EmailRecord, to: string] }>();
const { t } = useI18n();
const ids = { to: useId(), billing: useId(), billingHelp: useId() };
const toInput = useTemplateRef<HTMLInputElement>("toInput");

const to = ref("");
const billing = ref(false);
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: { record: EmailRecord; to: string } | null = null;

const typed = computed(() => to.value.trim());
const same = computed(() => typed.value.toLowerCase() === props.record.to_address.toLowerCase());
const offered = computed(() => props.record.billing && props.record.customer !== null);
watch(same, (now) => {
  if (now) {
    billing.value = false;
  }
});

const standing = computed(() => {
  const r = refusal.value;
  return r && (r.field !== "to" || to.value === r.seen) ? r : null;
});
const toError = computed(() => (standing.value?.field === "to" ? standing.value.message : ""));
const formError = computed(() => (standing.value && standing.value.field !== "to" ? standing.value.message : ""));

// Each time it opens, the window starts from the address that failed.
watch(
  open,
  (now) => {
    if (now) {
      to.value = props.record.to_address;
      billing.value = false;
      refusal.value = null;
      done = null;
    }
  },
  { immediate: true },
);

function shown(): void {
  toInput.value?.focus();
  toInput.value?.select();
}

async function submit(): Promise<void> {
  if (busy.value || !typed.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    done = { record: await resend(props.record.id, typed.value, billing.value && !same.value), to: typed.value };
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the email was being sent again: it went all the same, and the page says so now.
      closed();
    }
  } catch (e) {
    refusal.value = { field: refusedField(e), message: errorMessage(e), seen: to.value };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("resent", done.record, done.to);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('emails.resending.title')" @submit="submit" @shown="shown" @closed="closed">
    <p class="text-body-secondary">{{ t("emails.resending.body", { address: record.to_address }) }}</p>
    <div :class="offered ? 'mb-3' : 'mb-0'">
      <label class="form-label" :for="ids.to">
        {{ t("emails.resending.to") }} <span class="text-danger" aria-hidden="true">*</span>
      </label>
      <input
        :id="ids.to"
        ref="toInput"
        v-model="to"
        type="email"
        class="form-control"
        :class="{ 'is-invalid': toError }"
        required
        autocomplete="off"
        spellcheck="false"
      />
      <div v-if="toError" class="invalid-feedback">{{ toError }}</div>
    </div>
    <div v-if="offered" class="form-check">
      <input
        :id="ids.billing"
        v-model="billing"
        class="form-check-input"
        type="checkbox"
        :disabled="same"
        :aria-describedby="ids.billingHelp"
      />
      <label class="form-check-label" :for="ids.billing">
        {{ t("emails.resending.billing", { customer: record.customer!.name }) }}
      </label>
      <div :id="ids.billingHelp" class="form-text mt-0">
        {{ t("emails.resending.billingHelp", { address: record.to_address }) }}
      </div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("emails.resending.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="!typed || busy">
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("emails.resending.send") }}
      </button>
    </template>
  </BaseModal>
</template>
