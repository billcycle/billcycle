<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { refundCreditNote, type Back, type CreditNote } from "@/features/credit-notes/api";
import { useCreditNoteWords } from "@/features/credit-notes/composables/useCreditNoteWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { calendarDay } from "@/utils/dates";

// Refunding a credit note, in a window over its page: how much goes back, through which payment, paid when and how,
// what of it the payment has no room for and so stays account credit, and how the money gets there, which is the way
// it was paid, as a payment's refund says: to the card, through PayPal to the account it came from, or outside
// BillCycle for one recorded by hand. Nothing is asked: what goes back is all that is left, as far as the payment can
// take, so Refund only confirms it. Anything the server refuses is said in the window. Once refunded, the window
// closes, and only then says so (refunded), with the credit note as it now is.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ number: string; currency: string; unused: number; back: Back }>();
const emit = defineEmits<{ refunded: [note: CreditNote] }>();
const { t } = useI18n();
const words = useCreditNoteWords();
const pay = usePaymentWords();

const busy = ref(false);
const refusal = ref("");
let done: CreditNote | null = null;

const amount = (minor: number): string => words.amount(minor, props.currency);
// What goes back is what is left, as far as the payment has room (back.amount); the rest stays.
const going = computed(() => Math.min(props.unused, props.back.amount));
const rest = computed(() => props.unused - going.value);
// Where the money goes, as a payment's refund window says it.
const goesTo = computed(() => {
  const p = props.back.payment;
  if (!p.online) {
    return t("payments.refund.byHand");
  }
  if (p.method === "paypal") {
    return p.payer_email
      ? t("payments.refund.throughPayPalTo", { email: p.payer_email })
      : t("payments.refund.throughPayPal");
  }
  return t("payments.refund.toCard", { card: pay.how(p) });
});

// Each time it opens, the window starts afresh.
watch(open, (now) => {
  if (now) {
    refusal.value = "";
    done = null;
  }
});

async function submit(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  refusal.value = "";
  try {
    done = await refundCreditNote(props.number);
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the money was being given back: it went all the same, and the page says so now, or it would go on
      // offering to give it back.
      closed();
    }
  } catch (e) {
    refusal.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("refunded", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('creditNotes.refunding.title', { number })"
    @submit="submit"
    @closed="closed"
  >
    <p class="mb-3">
      <!-- The payment's number and the card it was paid with each stay on one line. -->
      <I18nT keypath="creditNotes.refunding.body" scope="global">
        <template #amount>{{ amount(going) }}</template>
        <template #payment
          ><span class="text-nowrap">{{ back.payment.number }}</span></template
        >
        <template #day>{{ calendarDay(back.payment.received_on) }}</template>
        <template #how
          ><span class="text-nowrap">{{ pay.how(back.payment) }}</span></template
        >
      </I18nT>
      <template v-if="rest > 0">{{ " " + t("creditNotes.refunding.rest", { amount: amount(rest) }) }}</template>
    </p>
    <p class="small text-body-secondary mb-0">{{ goesTo }}</p>
    <div v-if="refusal" class="alert alert-danger mt-3 mb-0" role="alert">{{ refusal }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("creditNotes.refunding.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="busy">
        {{ t("creditNotes.refunding.refund", { amount: amount(going) }) }}
      </button>
    </template>
  </BaseModal>
</template>
