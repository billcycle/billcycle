<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { refundPayment, refundReasons, type Payment, type RefundReason } from "@/features/payments/api";
import { usePaymentWords, type Way } from "@/features/payments/composables/usePaymentWords";
import { calendarDay } from "@/utils/dates";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Giving back money from a payment, in the drawing's window over its page or its invoice's: what it was (how much, with
// the card fee it carried on top, the day it came and how), then all of what can still go back, or part of it, typed;
// whether the card fee goes back too, ticked as the drawing has it, with what the payment provider keeps either way;
// why, from the drawing's four reasons (the customer asked, unless another is chosen), with a note, which Other needs;
// and what happens next. A payment made online goes back to its card, which the window names; one paid with PayPal
// goes back through PayPal to the PayPal account it came from, and its fee is PayPal's, as the window names them; one
// recorded by hand is given back outside BillCycle, which the window says, so that nobody waits for money it never
// sends. The invoice it is asked for from (invoice), on that invoice's page, is the one it comes off first, and is due
// again; on the payment's own page what no invoice took of it goes back first, and an invoice is due again only once
// the refund reaches past that; a payment that paid several says what comes off which. Opened at an amount (start), as
// for the money marked to give back, the window starts with part of it, that much. The button says how much goes back,
// in red, and waits for an amount it can read.
// What the server refuses is said under the field it names until that field is changed. Once given back, the window
// closes, and only then says so (refunded), with the payment as its page then shows it.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  number: string;
  // What the payment paid towards invoices and the card fee it carried on top; what can still go back, the fee counted
  // in, and how much of that is the fee; all in minor units of currency.
  paid: number;
  fee: number;
  refundable: number;
  refundableFee: number;
  currency: string;
  receivedOn: string;
  // How it came, and the payment provider it came through, "" for one recorded by hand; for one paid with PayPal, the
  // PayPal account it came from, "" when PayPal did not say.
  way: Way;
  provider: string;
  payer?: string;
  // How many invoices it paid, and the number of the one it is asked for from, "" on the payment's own page.
  invoices: number;
  invoice?: string;
  // What of it no invoice took, which goes back first from the payment's own page, and the amount the window starts
  // at, nothing for all of what can go back; both in minor units of currency.
  unapplied?: number;
  start?: number;
}>();
const emit = defineEmits<{ refunded: [payment: Payment] }>();
const { t, te, locale } = useI18n();
const words = usePaymentWords();
const ids = {
  all: useId(),
  part: useId(),
  amount: useId(),
  fee: useId(),
  feeHelp: useId(),
  why: useId(),
  note: useId(),
};

const form = reactive({ all: true, amount: "", fee: true, reason: "customer_asked" as RefundReason, note: "" });
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: Payment | null = null;

const symbol = computed(() => currencySymbol(props.currency, locale.value));
const amount = (minor: number): string => money(minor, props.currency, locale.value);
const how = computed(() => words.how(props.way));
const online = computed(() => props.provider !== "");
const paypal = computed(() => props.way.method === "paypal");
// Where the money goes: back to the card in the days a card takes, through PayPal to the account it came from, or
// outside BillCycle for one recorded by hand.
const goesTo = computed(() => {
  if (!online.value) {
    return t("payments.refund.byHand");
  }
  if (paypal.value) {
    return props.payer
      ? t("payments.refund.throughPayPalTo", { email: props.payer })
      : t("payments.refund.throughPayPal");
  }
  return t("payments.refund.toCard", { card: how.value });
});

// The card fee is asked about while some of it, and something besides, can still go back; once the fee is all that is
// left, it is what goes back, with nothing to ask. All of it is what can go back with the fee or without it.
const askFee = computed(() => props.refundableFee > 0 && props.refundable > props.refundableFee);
const withFee = computed(() => props.refundableFee > 0 && (form.fee || !askFee.value));
const most = computed(() => (withFee.value ? props.refundable : props.refundable - props.refundableFee));
const typed = computed(() => (form.all ? most.value : parseMoney(form.amount, props.currency, locale.value)));
const ready = computed(() => typed.value !== null && typed.value > 0);
// What the payment provider keeps of its own on a refund, in its words, for one the words know.
const keeps = computed(() => {
  const key = `payments.refund.keeps.${props.provider}`;
  return te(key) ? t(key) : "";
});
// Whether any of it comes off an invoice, which is then due again: not when the card fee is all that is left, nor, on
// the payment's own page, while it comes to no more than what no invoice took, less the share of the card fee it gives
// back, worked out as the server does.
const dueAgain = computed(() => {
  if (props.refundable <= props.refundableFee) {
    return false;
  }
  if (props.invoice) {
    return true;
  }
  const back = typed.value ?? most.value;
  const fee = withFee.value ? Math.round((back * props.refundableFee) / most.value) : 0;
  return back - fee > (props.unapplied ?? 0);
});

const held = (field: string): string =>
  field === "amount" || field === "fee"
    ? `${form.all}:${form.amount}:${form.fee}`
    : field === "reason"
      ? form.reason
      : field === "note"
        ? `${form.reason}:${form.note}`
        : "";
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
// A refusal is said under the field it names, the card fee's while it is asked about; any other is said below them all.
const FIELDS = new Set(["amount", "reason", "note"]);
const shownAt = (field: string): boolean => FIELDS.has(field) || (field === "fee" && askFee.value);
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() => (standing.value && !shownAt(standing.value.field) ? standing.value.message : ""));

// Each time it opens, the window starts afresh: all of what can go back, or part of it, the amount it is opened at, the
// card fee too, because the customer asked, with no note.
watch(open, (now) => {
  if (now) {
    const start = props.start ?? 0;
    const part = start > 0 && start < props.refundable;
    Object.assign(form, {
      all: !part,
      fee: true,
      amount: moneyTyped(part ? start : props.refundable, props.currency, locale.value),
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
      fee: withFee.value,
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
      {{
        fee > 0
          ? t(paypal ? "payments.refund.paidWithPayPalFee" : "payments.refund.paidWithFee", {
              amount: amount(paid),
              fee: amount(fee),
              day: calendarDay(receivedOn),
              how,
            })
          : t("payments.refund.paid", { amount: amount(paid), day: calendarDay(receivedOn), how })
      }}
      <template v-if="refundable < paid + fee">{{
        t("payments.refund.left", { amount: amount(refundable) })
      }}</template>
    </p>
    <div class="form-check">
      <input :id="ids.all" v-model="form.all" class="form-check-input" type="radio" :value="true" name="how-much" />
      <label class="form-check-label" :for="ids.all">{{ t("payments.refund.all", { amount: amount(most) }) }}</label>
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
    <div v-if="askFee" class="form-check mb-3">
      <input
        :id="ids.fee"
        v-model="form.fee"
        class="form-check-input"
        :class="{ 'is-invalid': fieldError('fee') }"
        type="checkbox"
        :aria-describedby="keeps ? ids.feeHelp : undefined"
      />
      <label class="form-check-label" :for="ids.fee">{{
        t(paypal ? "payments.refund.payPalFee" : "payments.refund.fee")
      }}</label>
      <div v-if="fieldError('fee')" class="invalid-feedback">{{ fieldError("fee") }}</div>
      <div v-if="keeps" :id="ids.feeHelp" class="form-text mt-0">{{ keeps }}</div>
    </div>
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
      {{ goesTo }}
      <template v-if="dueAgain">{{
        invoices > 1 && !invoice ? t("payments.refund.dueAgainMany") : t("payments.refund.dueAgain")
      }}</template>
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
