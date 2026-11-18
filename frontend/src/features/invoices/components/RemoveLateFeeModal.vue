<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { useAction } from "@/composables/useAction";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import { type LateFee, removeLateFee, type Sent } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { calendarDay } from "@/utils/dates";

// Removing a late fee from an invoice, the latest of those standing, asked first in a window, as the drawing's notice
// has Remove the fee and no window: which fee, the day it was added, and what the invoice owes once it comes off; and
// that nobody is emailed. The fee is kept in the invoice's history, and the next still comes when it would have. Once
// it is off, the window closes, and only then says so, handing the invoice as it is then to the page (done). A removal
// the server refuses, as for an invoice paid more than it comes to without the fee, is said in the window, in the
// server's words.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ invoice: Sent; fee: LateFee }>();
const emit = defineEmits<{ done: [invoice: Sent] }>();
const { t } = useI18n();
const toasts = usePageToasts();
const words = useInvoiceWords();
const tell = useLateEmit(emit);

const amount = (minor: number): string => words.amount(minor, props.invoice.currency);

const { handOn, closed } = useHandOn(open, (invoice: Sent) => {
  toasts.success(t("invoices.lateFee.removed", { fee: amount(props.fee.total), number: invoice.number }));
  tell("done", invoice);
});
const removing = useAction(async () => handOn(await removeLateFee(props.invoice.number, props.fee.fee_no)), {
  seen: open,
});

const body = computed(() =>
  t("invoices.lateFee.removeBody", {
    fee: amount(props.fee.total),
    day: calendarDay(props.fee.added_on),
    number: props.invoice.number,
    balance: amount(props.invoice.balance - props.fee.total),
  }),
);

// Each time it opens, it starts afresh.
watch(open, (now) => {
  if (now) {
    removing.error.value = "";
  }
});
</script>

<template>
  <BaseModal v-model:open="open" :title="t('invoices.lateFee.removeTitle')" @submit="removing.run()" @closed="closed">
    <p class="mb-0">{{ body }}</p>
    <div v-if="removing.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ removing.error.value }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("invoices.lateFee.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="removing.busy.value">
        {{ t("invoices.lateFee.remove") }}
      </button>
    </template>
  </BaseModal>
</template>
