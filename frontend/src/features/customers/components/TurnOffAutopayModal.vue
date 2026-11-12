<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { useAction } from "@/composables/useAction";
import { usePageToasts } from "@/composables/usePageToasts";
import type { Customer } from "@/features/customers/api";
import { type StaffAutopay, turnOffAutopay } from "@/features/payments/api";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";

// Turning a customer's autopay off, which staff do with the customer or on their word, asked first in a window, as
// nothing undoes it but the customer: what it does (each invoice emailed to pay from then on, nobody emailed that it
// is off, the method they saved kept), and that turning it back on takes them, in the portal. The drawing has the
// button and no window. Once it is off, the window closes, and only then says so, handing autopay as it left it to the
// page (done). Cancel, Escape or a click beside it still close the window while it is being turned off: it is turned
// off all the same, and the window says so when the answer comes, or the page would go on saying autopay is on.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ customer: Customer; autopay: StaffAutopay }>();
const emit = defineEmits<{ done: [autopay: StaffAutopay] }>();
const { t } = useI18n();
const toasts = usePageToasts();
const words = useAutopayWords();

let done: StaffAutopay | null = null;
const turning = useAction(async () => {
  done = await turnOffAutopay(props.customer.slug);
  if (open.value) {
    open.value = false;
  } else {
    closed();
  }
});

const body = computed(() => {
  const m = props.autopay.method;
  const first = m ? t("customers.autopay.offBody", { method: words.method(m) }) : t("customers.autopay.offBodyWaiting");
  return `${first} ${t("customers.autopay.offAgain", { who: words.who(props.customer.contact, props.customer.name) })}`;
});

// Each time it opens, it starts afresh.
watch(open, (now) => {
  if (now) {
    turning.error.value = "";
    done = null;
  }
});

function closed(): void {
  if (done) {
    toasts.success(t("customers.autopay.turnedOff", { name: props.customer.name }));
    emit("done", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('customers.autopay.offTitle', { name: customer.name })"
    @submit="turning.run()"
    @closed="closed"
  >
    <p class="mb-0">{{ body }}</p>
    <div v-if="turning.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ turning.error.value }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("customers.autopay.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="turning.busy.value">
        {{ t("customers.autopay.turnOff") }}
      </button>
    </template>
  </BaseModal>
</template>
