<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import { checkPayPal, checkStripe, type PayPalCheck, type StripeCheck } from "@/features/settings/api";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";

// Setup's third step: the payment providers, Stripe and PayPal, each optional, and the fee a payment through each
// carries. Each one's keys are saved to Settings › Payments as its own Save would save them: the provider is asked
// about them before they are kept, so keys that do not work are refused here rather than found out by the first
// customer to pay. Check with Stripe and Check with PayPal ask without saving, and say whose account the keys are. The
// payment events are added later, in Settings › Payments, as the step says: until they are, Home's list says what is
// left. Skip for now leaves it all for later; customers see their invoices without it, and staff record what is paid
// by hand.
//
// Each fee is one box, a percent, as the drawing has it: 0 turns the fee off, anything else turns it on at that
// percent. It starts as the fee stands, 0 while it is off, which it is on a new install; the fixed amount and the fee's
// wording are Settings › Payments' own.
const emit = defineEmits<{ back: []; done: [] }>();
const { t, locale } = useI18n();
const stripe = useSettingsForm("stripe");
const paypal = useSettingsForm("paypal");
const payments = useSettingsForm("payments");
const forms = [stripe, paypal, payments];
const ids = {
  publishable: useId(),
  secret: useId(),
  secretHelp: useId(),
  fee: useId(),
  feeHelp: useId(),
  keyError: useId(),
  feeError: useId(),
  clientId: useId(),
  paypalSecret: useId(),
  paypalSecretHelp: useId(),
  paypalKeyError: useId(),
  paypalFee: useId(),
  paypalFeeHelp: useId(),
  paypalFeeError: useId(),
};

const keys = stripe.values;
const saved = computed(() => !!stripe.settings.value.stripe_secret_key?.set);
const secret = computed({
  get: () => (typeof keys.stripe_secret_key === "string" ? keys.stripe_secret_key : ""),
  set: (typed: string) => (keys.stripe_secret_key = typed),
});
const paypalKeys = paypal.values;
const paypalSaved = computed(() => !!paypal.settings.value.paypal_secret?.set);
const paypalSecret = computed({
  get: () => (typeof paypalKeys.paypal_secret === "string" ? paypalKeys.paypal_secret : ""),
  set: (typed: string) => (paypalKeys.paypal_secret = typed),
});
const errorFor = (name: string): string => forms.find((f) => f.refused.setting === name)?.refused.message ?? "";
// The refusal that names no field, said above the step's buttons.
const refusal = computed(() => forms.find((f) => f.refused.message && !f.refused.setting)?.refused.message ?? "");

// ---- the checks, of the keys as typed: each provider's own, and what it answered
const checked = ref<StripeCheck | null>(null);
const checkError = ref("");
const paypalChecked = ref<PayPalCheck | null>(null);
const paypalCheckError = ref("");
const checking = ref(false);
watch(
  () => [keys.stripe_publishable_key, keys.stripe_secret_key],
  () => {
    checked.value = null;
    checkError.value = "";
  },
);
watch(
  () => [paypalKeys.paypal_client_id, paypalKeys.paypal_secret],
  () => {
    paypalChecked.value = null;
    paypalCheckError.value = "";
  },
);
const answered = computed(() => {
  const c = checked.value;
  if (!c) {
    return "";
  }
  const mode = c.account.live ? t("stripeSettings.live") : t("stripeSettings.test");
  return c.account.name ? t("setup.answered", { name: c.account.name, mode }) : t("setup.answeredRestricted", { mode });
});
// PayPal may not name the business behind the keys; the mode is said either way.
const paypalAnswered = computed(() => {
  const c = paypalChecked.value;
  if (!c) {
    return "";
  }
  const mode = c.account.live ? t("paypalSettings.live") : t("paypalSettings.sandbox");
  return c.account.name
    ? t("setup.paypalAnswered", { name: c.account.name, mode })
    : t("setup.paypalUnnamed", { mode });
});
async function check(): Promise<void> {
  checking.value = true;
  checked.value = null;
  checkError.value = "";
  try {
    checked.value = await checkStripe(stripe.changes.value);
  } catch (e) {
    checkError.value = errorMessage(e);
  } finally {
    checking.value = false;
  }
}
async function checkWithPayPal(): Promise<void> {
  checking.value = true;
  paypalChecked.value = null;
  paypalCheckError.value = "";
  try {
    paypalChecked.value = await checkPayPal(paypal.changes.value);
  } catch (e) {
    paypalCheckError.value = errorMessage(e);
  } finally {
    checking.value = false;
  }
}

// ---- the fees, each a percent typed with the reader's decimal mark
const fee = ref("");
const feeWrong = ref(false);
const paypalFee = ref("");
const paypalFeeWrong = ref(false);
const decimalMark = computed(
  () => new Intl.NumberFormat(locale.value).formatToParts(1.5).find((p) => p.type === "decimal")?.value ?? ".",
);
function feeRead(s: string): number | null {
  const plain = s.trim().replace(decimalMark.value, ".");
  return /^\d+(\.\d+)?$/.test(plain) ? Number(plain) : null;
}
// feeShown is a fee as its box starts: its percent while it is on, and 0 while it is off.
function feeShown(on: string, percent: string): string {
  return new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2, useGrouping: false }).format(
    payments.values[on] === true ? Number(payments.values[percent] ?? 0) : 0,
  );
}
watch(fee, () => (feeWrong.value = false));
watch(paypalFee, () => (paypalFeeWrong.value = false));

onMounted(async () => {
  await Promise.all(forms.map((f) => f.load()));
  fee.value = feeShown("card_fee", "card_fee_percent");
  paypalFee.value = feeShown("paypal_fee", "paypal_fee_percent");
});

const ready = computed(() => forms.every((f) => f.ready.value));
const busy = computed(() => forms.some((f) => f.busy.value) || checking.value);
const loadError = computed(() => forms.map((f) => f.loadError.value).find((e) => e) ?? "");

// Continue saves Stripe's keys and PayPal's, which the server checks with each provider first, then the fees, and goes
// on once all are kept. Keys a provider took stay saved when the next is refused, so Continue again saves only what is
// left.
async function submit(): Promise<void> {
  const card = feeRead(fee.value);
  const pp = feeRead(paypalFee.value);
  feeWrong.value = card === null;
  paypalFeeWrong.value = pp === null;
  if (card === null || pp === null) {
    return;
  }
  payments.values.card_fee = card > 0;
  if (card > 0) {
    payments.values.card_fee_percent = card;
  }
  payments.values.paypal_fee = pp > 0;
  if (pp > 0) {
    payments.values.paypal_fee_percent = pp;
  }
  for (const form of forms) {
    if (form.dirty.value.length > 0 && !(await form.save())) {
      return;
    }
  }
  emit("done");
}
</script>

<template>
  <form novalidate @submit.prevent="submit">
    <h2 class="h3 mb-1">{{ t("setup.payments") }}</h2>
    <p class="small text-body-secondary mb-3">{{ t("setup.paymentsLead") }}</p>
    <div v-if="loadError" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ loadError }}</div>
    </div>
    <template v-if="ready">
      <div class="border rounded-3 p-3 mb-3">
        <div class="d-flex align-items-center gap-2 mb-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-stripe"></i></span>
          <div class="min-w-0 flex-grow-1">
            <div class="fw-semibold">{{ t("paymentSettings.stripe") }}</div>
            <div class="small text-body-secondary">{{ t("setup.stripeWhat") }}</div>
          </div>
          <BaseChip>{{ t("setup.optionalChip") }}</BaseChip>
        </div>
        <div class="mb-3">
          <label class="form-label" :for="ids.publishable">{{ t("stripeSettings.publishable") }}</label>
          <input
            :id="ids.publishable"
            v-model.trim="keys.stripe_publishable_key"
            class="form-control font-monospace"
            :class="{ 'is-invalid': errorFor('stripe_publishable_key') }"
            :placeholder="t('stripeSettings.publishablePlaceholder')"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            :aria-describedby="errorFor('stripe_publishable_key') ? ids.keyError : undefined"
          />
          <div v-if="errorFor('stripe_publishable_key')" :id="ids.keyError" class="invalid-feedback">
            {{ errorFor("stripe_publishable_key") }}
          </div>
        </div>
        <div class="mb-3">
          <label class="form-label" :for="ids.secret">{{ t("stripeSettings.secret") }}</label>
          <input
            :id="ids.secret"
            v-model.trim="secret"
            type="password"
            class="form-control font-monospace"
            :class="{ 'is-invalid': errorFor('stripe_secret_key') }"
            :placeholder="saved ? t('setup.secretSaved') : t('stripeSettings.secretPlaceholder')"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            :aria-describedby="[ids.secretHelp, errorFor('stripe_secret_key') ? ids.keyError : ''].join(' ').trim()"
          />
          <div v-if="errorFor('stripe_secret_key')" :id="ids.keyError" class="invalid-feedback">
            {{ errorFor("stripe_secret_key") }}
          </div>
          <div :id="ids.secretHelp" class="form-text">{{ t("setup.secretHelp") }}</div>
        </div>
        <div class="d-flex flex-wrap align-items-center gap-2">
          <button type="button" class="btn btn-outline-secondary" :disabled="busy || !secret.trim()" @click="check">
            <i class="bi bi-plug me-1" aria-hidden="true"></i>{{ t("stripeSettings.checkWith") }}
          </button>
          <span v-if="checked" class="small text-success d-inline-flex align-items-center gap-1" role="status">
            <i class="bi bi-check-circle-fill" aria-hidden="true"></i>{{ answered }}
          </span>
          <span v-else-if="checkError" class="small text-danger d-inline-flex align-items-center gap-1" role="alert">
            <i class="bi bi-exclamation-octagon-fill" aria-hidden="true"></i>{{ checkError }}
          </span>
        </div>
        <ul v-if="checked?.problems.length" class="small text-warning-emphasis mt-2 mb-0">
          <li v-for="problem in checked.problems" :key="problem">{{ problem }}</li>
        </ul>
        <div class="mt-3">
          <label class="form-label" :for="ids.fee">{{ t("setup.fee") }}</label>
          <div style="max-width: 9rem">
            <div class="input-group" :class="{ 'has-validation': feeWrong || errorFor('card_fee_percent') }">
              <input
                :id="ids.fee"
                v-model="fee"
                class="form-control text-end"
                :class="{ 'is-invalid': feeWrong || errorFor('card_fee_percent') }"
                inputmode="decimal"
                :aria-describedby="
                  [ids.feeHelp, feeWrong || errorFor('card_fee_percent') ? ids.feeError : ''].join(' ').trim()
                "
              />
              <span class="input-group-text">%</span>
            </div>
          </div>
          <div v-if="feeWrong" :id="ids.feeError" class="invalid-feedback d-block">{{ t("setup.feeWrong") }}</div>
          <div v-else-if="errorFor('card_fee_percent')" :id="ids.feeError" class="invalid-feedback d-block">
            {{ errorFor("card_fee_percent") }}
          </div>
          <div :id="ids.feeHelp" class="form-text">{{ t("setup.feeHelp") }}</div>
        </div>
      </div>

      <div class="border rounded-3 p-3 mb-3">
        <div class="d-flex align-items-center gap-2 mb-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-paypal"></i></span>
          <div class="min-w-0 flex-grow-1">
            <div class="fw-semibold">{{ t("paymentSettings.paypal") }}</div>
            <div class="small text-body-secondary">{{ t("setup.paypalWhat") }}</div>
          </div>
          <BaseChip>{{ t("setup.optionalChip") }}</BaseChip>
        </div>
        <div class="row g-3">
          <div class="col-sm-6">
            <label class="form-label" :for="ids.clientId">{{ t("paypalSettings.clientId") }}</label>
            <input
              :id="ids.clientId"
              v-model.trim="paypalKeys.paypal_client_id"
              class="form-control font-monospace"
              :class="{ 'is-invalid': errorFor('paypal_client_id') }"
              :placeholder="t('paypalSettings.keyPlaceholder')"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
              :aria-describedby="errorFor('paypal_client_id') ? ids.paypalKeyError : undefined"
            />
            <div v-if="errorFor('paypal_client_id')" :id="ids.paypalKeyError" class="invalid-feedback">
              {{ errorFor("paypal_client_id") }}
            </div>
          </div>
          <div class="col-sm-6">
            <label class="form-label" :for="ids.paypalSecret">{{ t("paypalSettings.secret") }}</label>
            <input
              :id="ids.paypalSecret"
              v-model.trim="paypalSecret"
              type="password"
              class="form-control font-monospace"
              :class="{ 'is-invalid': errorFor('paypal_secret') }"
              :placeholder="paypalSaved ? t('setup.secretSaved') : t('paypalSettings.keyPlaceholder')"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
              :aria-describedby="
                [ids.paypalSecretHelp, errorFor('paypal_secret') ? ids.paypalKeyError : ''].join(' ').trim()
              "
            />
            <div v-if="errorFor('paypal_secret')" :id="ids.paypalKeyError" class="invalid-feedback">
              {{ errorFor("paypal_secret") }}
            </div>
            <div :id="ids.paypalSecretHelp" class="form-text">{{ t("setup.sealed") }}</div>
          </div>
        </div>
        <div class="d-flex flex-wrap align-items-center gap-2 mt-3">
          <button
            type="button"
            class="btn btn-outline-secondary"
            :disabled="busy || !paypalSecret.trim()"
            @click="checkWithPayPal"
          >
            <i class="bi bi-plug me-1" aria-hidden="true"></i>{{ t("paypalSettings.checkWith") }}
          </button>
          <span v-if="paypalChecked" class="small text-success d-inline-flex align-items-center gap-1" role="status">
            <i class="bi bi-check-circle-fill" aria-hidden="true"></i>{{ paypalAnswered }}
          </span>
          <span
            v-else-if="paypalCheckError"
            class="small text-danger d-inline-flex align-items-center gap-1"
            role="alert"
          >
            <i class="bi bi-exclamation-octagon-fill" aria-hidden="true"></i>{{ paypalCheckError }}
          </span>
        </div>
        <ul v-if="paypalChecked?.problems.length" class="small text-warning-emphasis mt-2 mb-0">
          <li v-for="problem in paypalChecked.problems" :key="problem">{{ problem }}</li>
        </ul>
        <div class="mt-3">
          <label class="form-label" :for="ids.paypalFee">{{ t("setup.paypalFee") }}</label>
          <div style="max-width: 9rem">
            <div class="input-group" :class="{ 'has-validation': paypalFeeWrong || errorFor('paypal_fee_percent') }">
              <input
                :id="ids.paypalFee"
                v-model="paypalFee"
                class="form-control text-end"
                :class="{ 'is-invalid': paypalFeeWrong || errorFor('paypal_fee_percent') }"
                inputmode="decimal"
                :aria-describedby="
                  [ids.paypalFeeHelp, paypalFeeWrong || errorFor('paypal_fee_percent') ? ids.paypalFeeError : '']
                    .join(' ')
                    .trim()
                "
              />
              <span class="input-group-text">%</span>
            </div>
          </div>
          <div v-if="paypalFeeWrong" :id="ids.paypalFeeError" class="invalid-feedback d-block">
            {{ t("setup.feeWrong") }}
          </div>
          <div v-else-if="errorFor('paypal_fee_percent')" :id="ids.paypalFeeError" class="invalid-feedback d-block">
            {{ errorFor("paypal_fee_percent") }}
          </div>
          <div :id="ids.paypalFeeHelp" class="form-text">{{ t("setup.paypalFeeHelp") }}</div>
        </div>
      </div>
    </template>
    <p class="small text-body-secondary mb-0">{{ t("setup.paymentsLater") }}</p>
    <div v-if="refusal" class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ refusal }}</div>
    </div>
    <div class="d-flex flex-wrap align-items-center gap-2 mt-4 pt-3 border-top">
      <button type="button" class="btn btn-outline-secondary" @click="emit('back')">{{ t("setup.back") }}</button>
      <span class="ms-auto d-flex flex-wrap gap-2">
        <button type="button" class="btn btn-link" @click="emit('done')">{{ t("setup.skip") }}</button>
        <button type="submit" class="btn btn-primary" :disabled="!ready || busy">{{ t("setup.next") }}</button>
      </span>
    </div>
  </form>
</template>
