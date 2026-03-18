<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { refundPayment, refundReasons, type Payment, type RefundReason } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { calendarDay } from "@/utils/dates";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Giving back money from a payment, in the drawing's window over its page or its invoice's: what it was (how much, the
// day it came and how), then all of what can still go back, or part of it, typed; why, from the drawing's four reasons
// (the customer asked, unless another is chosen), with a note, which Other needs; and what happens next. A payment
// recorded by hand is given back outside BillCycle, which the window says, so that nobody waits for money it never
// sends. The invoice it is asked for from (invoice), on that invoice's page, is the one it comes off first, and is due
// again; a payment that paid several says what comes off which. The button says how much goes back, in red, and waits
// for an amount it can read. What the server refuses is said under the field it names until that field is changed.
// Once given back, the window closes, and only then says so (refunded), with the payment as its page then shows it.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  number: string;
  // What the payment paid towards invoices, and what of it can still go back, in minor units of currency.
  paid: number;
  refundable: number;
  currency: string;
  receivedOn: string;
  method: string;
  reference: string;
  // How many invoices it paid, and the number of the one it is asked for from, "" on the payment's own page.
  invoices: number;
  invoice?: string;
}>();
const emit = defineEmits<{ refunded: [payment: Payment] }>();
const { t, locale } = useI18n();
const words = usePaymentWords();
const ids = { all: useId(), part: useId(), amount: useId(), why: useId(), note: useId() };

const form = reactive({ all: true, amount: "", reason: "customer_asked" as RefundReason, note: "" });
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: Payment | null = null;

const symbol = computed(() => currencySymbol(props.currency, locale.value));
const amount = (minor: number): string => money(minor, props.currency, locale.value);
const typed = computed(() => (form.all ? props.refundable : parseMoney(form.amount, props.currency, locale.value)));
const ready = computed(() => typed.value !== null && typed.value > 0);
const how = computed(() => words.method(props.method, props.reference));

const held = (field: string): string =>
  field === "amount"
    ? `${form.all}:${form.amount}`
    : field === "reason"
      ? form.reason
      : field === "note"
        ? `${form.reason}:${form.note}`
        : "";
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const FIELDS = new Set(["amount", "reason", "note"]);
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() => (standing.value && !FIELDS.has(standing.value.field) ? standing.value.message : ""));

// Each time it opens, the window starts afresh: all of what can go back, because the customer asked, with no note.
watch(open, (now) => {
  if (now) {
    Object.assign(form, {
      all: true,
      amount: moneyTyped(props.refundable, props.currency, locale.value),
      reason: "customer_asked",
      note: "",
    });
    refusal.value = null;
    done = null;
  }
});

async function submit(): Promise<void> {
  if (busy.value || !ready.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    done = await refundPayment(props.number, {
      amount: typed.value ?? 0,
      reason: form.reason,
      note: form.note,
      invoice: props.invoice ?? "",
    });
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the refund was being recorded: it was recorded all the same, and is told of now, or the page would
      // offer to give the money back again.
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
    emit("refunded", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('payments.refund.title')" @submit="submit" @closed="closed">
    <p class="mb-3">
      {{ t("payments.refund.paid", { amount: amount(paid), day: calendarDay(receivedOn), how }) }}
      <template v-if="refundable < paid">{{ t("payments.refund.left", { amount: amount(refundable) }) }}</template>
    </p>
    <div class="form-check">
      <input :id="ids.all" v-model="form.all" class="form-check-input" type="radio" :value="true" name="how-much" />
      <label class="form-check-label" :for="ids.all">{{
        t("payments.refund.all", { amount: amount(refundable) })
      }}</label>
    </div>
    <div class="form-check mb-3">
      <input :id="ids.part" v-model="form.all" class="form-check-input" type="radio" :value="false" name="how-much" />
      <label class="form-check-label" :for="ids.part">{{ t("payments.refund.part") }}</label>
    </div>
    <div v-if="!form.all" class="mb-3">
      <label class="form-label" :for="ids.amount">{{ t("payments.refund.amount") }}</label>
      <div class="input-group" :class="{ 'has-validation': fieldError('amount') }">
        <span class="input-group-text">{{ symbol }}</span>
        <input
          :id="ids.amount"
          v-model="form.amount"
          class="form-control text-end"
          :class="{ 'is-invalid': fieldError('amount') }"
          inputmode="decimal"
          autocomplete="off"
        />
        <div v-if="fieldError('amount')" class="invalid-feedback">{{ fieldError("amount") }}</div>
      </div>
    </div>
    <div v-else-if="fieldError('amount')" class="text-danger small mb-3">{{ fieldError("amount") }}</div>
    <div class="mb-3">
      <label class="form-label" :for="ids.why">{{ t("payments.refund.why") }}</label>
      <select :id="ids.why" v-model="form.reason" class="form-select" :class="{ 'is-invalid': fieldError('reason') }">
        <option v-for="r in refundReasons" :key="r" :value="r">{{ t(`payments.refund.reasons.${r}`) }}</option>
      </select>
      <div v-if="fieldError('reason')" class="invalid-feedback">{{ fieldError("reason") }}</div>
    </div>
    <div class="mb-3">
      <label class="form-label" :for="ids.note">
        {{ t("payments.refund.note") }}
        <span v-if="form.reason !== 'other'" class="fw-normal text-body-secondary">{{
          t("payments.refund.optional")
        }}</span>
      </label>
      <input
        :id="ids.note"
        v-model="form.note"
        class="form-control"
        :class="{ 'is-invalid': fieldError('note') }"
        maxlength="1000"
        autocomplete="off"
      />
      <div v-if="fieldError('note')" class="invalid-feedback">{{ fieldError("note") }}</div>
    </div>
    <p class="small text-body-secondary mb-0">
      {{ t("payments.refund.byHand") }}
      {{ invoices > 1 && !invoice ? t("payments.refund.dueAgainMany") : t("payments.refund.dueAgain") }}
    </p>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("payments.refund.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="!ready || busy">
        {{
          ready && typed ? t("payments.refund.refundAmount", { amount: amount(typed) }) : t("payments.refund.refund")
        }}
      </button>
    </template>
  </BaseModal>
</template>
