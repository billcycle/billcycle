<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import { recordPayment, type CustomerRef, type Method, type Payment } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { FieldShape, FieldValues } from "@/utils/customFields";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Recording a payment towards one invoice, in the drawing's window over it: how much (what is left to pay of it unless
// another amount is typed, with the balance under it), the day it was paid (today unless another is chosen, and never
// a day to come), how it came and what staff write with it. The button says what it records, and waits for an amount
// it can read. What the server refuses is said under the field it names until that field is changed: a share the
// invoice is not owed is said under the amount, which is the share here. Once recorded, the window closes, and only
// then says so (recorded), with the payment as its page shows it. Under the fields, a switch, on unless turned off,
// emails the receipt to every address the customer's invoices go to (receiptTo); with none, there is no switch, and
// no receipt is emailed. It comes by one of the ways Settings › Payments offers (methods), the first unless another is
// chosen.
//
// The window asks for none of the business's own fields on payments but those a payment from this customer must hold
// (fields), which the server says, so that what it records is not refused for a field it never showed: each after the
// reference, marked required, its refusal said under it. The drawing's window has none, as nothing is required of it.
const open = defineModel<boolean>("open", { required: true });
const props = withDefaults(
  defineProps<{
    number: string;
    customer: CustomerRef;
    // What is left to pay, in minor units of currency.
    balance: number;
    currency: string;
    // The business's day, which it was paid on unless another is chosen, and the latest it can have been paid on.
    today: string;
    // Every address the customer's invoices go to, where the receipt is emailed.
    receiptTo: string[];
    // The ways a payment recorded by hand may come, as Settings › Payments offers them.
    methods: Method[];
    // The business's own fields a payment from the customer must hold.
    fields?: FieldShape[];
  }>(),
  { fields: () => [] },
);
const emit = defineEmits<{ recorded: [payment: Payment] }>();
const { t, locale } = useI18n();
const words = usePaymentWords();
const ids = { amount: useId(), balance: useId(), paidOn: useId(), how: useId(), reference: useId(), receipt: useId() };

const form = reactive({ amount: "", paidOn: "", method: "check" as Method, reference: "", emailReceipt: true });
const values = ref<FieldValues>({});
const fieldHelp = computed(() => Object.fromEntries(props.fields.map((f) => [f.var, t("customFields.help")])));
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: Payment | null = null;

const symbol = computed(() => currencySymbol(props.currency, locale.value));
const amount = (minor: number): string => money(minor, props.currency, locale.value);
const typed = computed(() => parseMoney(form.amount, props.currency, locale.value));
const ready = computed(() => typed.value !== null && typed.value > 0);

// A refusal of the invoices is about how much goes to this one, which is the amount.
const fieldOf = (field: string): string => (field === "invoices" ? "amount" : field);
function held(field: string): string {
  switch (field) {
    case "amount":
      return form.amount;
    case "received_on":
      return form.paidOn;
    case "method":
      return form.method;
    case "reference":
      return form.reference;
  }
  return field.startsWith("fields.") ? JSON.stringify(values.value[field.slice("fields.".length)] ?? "") : "";
}
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const FIELDS = new Set(["amount", "received_on", "method", "reference"]);
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const placed = (field: string): boolean => FIELDS.has(field) || props.fields.some((f) => field === `fields.${f.var}`);
const fieldsError = computed(() => standing.value ?? { field: "", message: "" });
const formError = computed(() => (standing.value && !placed(standing.value.field) ? standing.value.message : ""));

// Each time it opens, the window starts afresh: the balance, paid today, the first way offered, with the receipt
// emailed.
watch(open, (now) => {
  if (now) {
    Object.assign(form, {
      amount: moneyTyped(props.balance, props.currency, locale.value),
      paidOn: props.today,
      // Settings › Payments always offers one way at least.
      method: props.methods[0] ?? "check",
      reference: "",
      emailReceipt: true,
    });
    values.value = {};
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
    const share = typed.value ?? 0;
    done = await recordPayment({
      customer: props.customer.slug,
      amount: share,
      received_on: form.paidOn,
      method: form.method,
      reference: form.reference,
      invoices: [{ number: props.number, amount: share }],
      left_over: "",
      email_receipt: form.emailReceipt && props.receiptTo.length > 0,
      fields: { ...values.value },
    });
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the payment was being recorded, before there was anything to say: it was recorded all the same,
      // and is told of now, or the page would offer to record it again.
      closed();
    }
  } catch (e) {
    const field = fieldOf(refusedField(e));
    refusal.value = { field, message: errorMessage(e), seen: held(field) };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("recorded", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('payments.dialog.title')" @submit="submit" @closed="closed">
    <div class="row g-3">
      <div class="col-sm-6">
        <label class="form-label" :for="ids.amount">{{ t("payments.dialog.amount") }}</label>
        <div class="input-group" :class="{ 'has-validation': fieldError('amount') }">
          <span class="input-group-text">{{ symbol }}</span>
          <input
            :id="ids.amount"
            v-model="form.amount"
            class="form-control text-end"
            :class="{ 'is-invalid': fieldError('amount') }"
            inputmode="decimal"
            autocomplete="off"
            :aria-describedby="ids.balance"
          />
          <div v-if="fieldError('amount')" class="invalid-feedback">{{ fieldError("amount") }}</div>
        </div>
        <div :id="ids.balance" class="form-text">{{ t("payments.dialog.balance", { amount: amount(balance) }) }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.paidOn">{{ t("payments.dialog.paidOn") }}</label>
        <input
          :id="ids.paidOn"
          v-model="form.paidOn"
          type="date"
          class="form-control"
          :class="{ 'is-invalid': fieldError('received_on') }"
          :max="today"
        />
        <div v-if="fieldError('received_on')" class="invalid-feedback">{{ fieldError("received_on") }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.how">{{ t("payments.dialog.how") }}</label>
        <select :id="ids.how" v-model="form.method" class="form-select" :class="{ 'is-invalid': fieldError('method') }">
          <option v-for="m in methods" :key="m" :value="m">{{ words.methodName(m) }}</option>
        </select>
        <div v-if="fieldError('method')" class="invalid-feedback">{{ fieldError("method") }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.reference">
          {{ t("payments.dialog.reference") }}
          <span class="fw-normal text-body-secondary">{{ t("payments.dialog.optional") }}</span>
        </label>
        <input
          :id="ids.reference"
          v-model="form.reference"
          class="form-control"
          :class="{ 'is-invalid': fieldError('reference') }"
          :placeholder="t('payments.new.referencePlaceholder')"
          maxlength="200"
          autocomplete="off"
        />
        <div v-if="fieldError('reference')" class="invalid-feedback">{{ fieldError("reference") }}</div>
      </div>
      <CustomFieldInputs v-model="values" :fields="fields" :error="fieldsError" :help="fieldHelp" col="col-sm-6" />
      <div v-if="receiptTo.length" class="col-12">
        <div class="form-check form-switch">
          <input :id="ids.receipt" v-model="form.emailReceipt" class="form-check-input" type="checkbox" role="switch" />
          <label class="form-check-label" :for="ids.receipt">{{
            t("payments.dialog.emailReceipt", { to: words.toWhom(receiptTo) })
          }}</label>
        </div>
      </div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("payments.dialog.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="!ready || busy">
        {{
          ready && typed ? t("payments.dialog.recordAmount", { amount: amount(typed) }) : t("payments.dialog.record")
        }}
      </button>
    </template>
  </BaseModal>
</template>
