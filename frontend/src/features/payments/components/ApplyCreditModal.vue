<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { type Applied, applyCredit, type Credit } from "@/features/payments/api";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Applying a customer's account credit to an invoice of theirs, in the drawing's window over it: how much credit they
// have, and the payments it came from; how much of it to apply, which starts as the most there is or the invoice can
// still be paid, whichever is less, with the invoice's balance under it and what a bank payment towards it still
// clearing brings, which credit does not take the place of; and what is left of the credit and of the invoice after.
// More than that is said to be too much under the field, and the button waits for an amount it can apply. What the
// server refuses is said under the field it names until the amount is changed, or below it all. Once applied, the
// window closes, and only then says so (applied), with the invoice as it left it and how much was applied.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  number: string;
  // Whose credit it is, by name.
  customer: string;
  credit: Credit;
  // What the invoice owes, what bank payments still clearing bring it, and so what it can still be paid, all in minor
  // units of currency, the credit's.
  balance: number;
  clearing: number;
  payable: number;
  currency: string;
}>();
const emit = defineEmits<{ applied: [invoice: Applied, amount: number] }>();
const { t, locale } = useI18n();
const ids = { amount: useId(), help: useId() };

const typedText = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: { invoice: Applied; amount: number } | null = null;

const symbol = computed(() => currencySymbol(props.currency, locale.value));
const amount = (minor: number): string => money(minor, props.currency, locale.value);
const from = computed(() =>
  new Intl.ListFormat(locale.value, { type: "conjunction" }).format(props.credit.from.map((p) => p.number)),
);
const most = computed(() => Math.max(Math.min(props.credit.amount, props.payable), 0));
const typed = computed(() => parseMoney(typedText.value, props.currency, locale.value));
const tooMuch = computed(() => typed.value !== null && typed.value > most.value);
const ready = computed(() => typed.value !== null && typed.value > 0 && !tooMuch.value);
// What is left of each once the amount typed is applied; what cannot be applied leaves them as they are.
const applying = computed(() => (ready.value ? (typed.value ?? 0) : 0));

const standing = computed(() => {
  const r = refusal.value;
  return r && r.seen === typedText.value ? r : null;
});
const fieldError = computed(() => {
  if (tooMuch.value) {
    return t("payments.credit.tooMuch", { amount: amount(most.value) });
  }
  return standing.value?.field === "amount" ? standing.value.message : "";
});
const formError = computed(() => (standing.value && standing.value.field !== "amount" ? standing.value.message : ""));

// Each time it opens, the window starts afresh: the most that can be applied, nothing said.
watch(open, (now) => {
  if (now) {
    typedText.value = moneyTyped(most.value, props.currency, locale.value);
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
  const asked = typed.value ?? 0;
  try {
    done = { invoice: await applyCredit({ invoice: props.number, amount: asked }), amount: asked };
    if (open.value) {
      open.value = false;
    } else {
      // Closed while it was being applied: it was applied all the same, and is told of now, or the page would offer the
      // credit again.
      closed();
    }
  } catch (e) {
    refusal.value = { field: refusedField(e), message: errorMessage(e), seen: typedText.value };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("applied", done.invoice, done.amount);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('payments.credit.title')" @submit="submit" @closed="closed">
    <p>{{ t("payments.credit.has", { customer, amount: amount(credit.amount), from }) }}</p>
    <div class="mb-3">
      <label class="form-label" :for="ids.amount">{{ t("payments.credit.applyTo", { number }) }}</label>
      <div class="input-group" :class="{ 'has-validation': fieldError }">
        <span class="input-group-text">{{ symbol }}</span>
        <input
          :id="ids.amount"
          v-model="typedText"
          class="form-control text-end"
          :class="{ 'is-invalid': fieldError }"
          inputmode="decimal"
          autocomplete="off"
          :aria-describedby="ids.help"
        />
        <div v-if="fieldError" class="invalid-feedback">{{ fieldError }}</div>
      </div>
      <div :id="ids.help" class="form-text">
        {{
          clearing > 0
            ? t("payments.credit.helpClearing", { balance: amount(balance), clearing: amount(clearing) })
            : t("payments.credit.help", { balance: amount(balance) })
        }}
      </div>
    </div>
    <div class="bc-row-line">
      <span class="text-body-secondary">{{ t("payments.credit.leftAfter") }}</span><span class="text-end">{{
        amount(credit.amount - applying)
      }}</span>
    </div>
    <div class="bc-row-line">
      <span class="text-body-secondary">{{ t("payments.credit.balanceAfter") }}</span><span class="text-end">{{
        amount(balance - applying)
      }}</span>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("payments.credit.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="!ready || busy">
        {{
          busy
            ? t("payments.credit.applying")
            : ready
              ? t("payments.credit.applyAmount", { amount: amount(applying) })
              : t("payments.credit.apply")
        }}
      </button>
    </template>
  </BaseModal>
</template>
