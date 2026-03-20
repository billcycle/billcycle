<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import { checkStripe, type StripeCheck } from "@/features/settings/api";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";

// Setup's third step: Stripe, which takes payments online, and the fee a payment by card carries. Its keys are saved to
// Settings › Payments as its own Save would save them: Stripe is asked about them before they are kept, so a key that
// does not work is refused here rather than found out by the first customer to pay. Check with Stripe asks without
// saving, and says whose account the keys are. Stripe's payment events are added later, in Settings › Payments, as
// the step says: until they are, Home's list says what is left. Skip for now leaves it all for later; customers see
// their invoices without it, and staff record what is paid by hand.
//
// The fee is one box, a percent, as the drawing has it: 0 turns the fee off, anything else turns it on at that
// percent. It starts as the fee stands, 0 while it is off, which it is on a new install; the fixed amount and the
// fee's wording are Settings › Payments' own.
const emit = defineEmits<{ back: []; done: [] }>();
const { t, locale } = useI18n();
const stripe = useSettingsForm("stripe");
const payments = useSettingsForm("payments");
const ids = {
  publishable: useId(),
  secret: useId(),
  secretHelp: useId(),
  fee: useId(),
  feeHelp: useId(),
  keyError: useId(),
  feeError: useId(),
};

const keys = stripe.values;
const saved = computed(() => !!stripe.settings.value.stripe_secret_key?.set);
const secret = computed({
  get: () => (typeof keys.stripe_secret_key === "string" ? keys.stripe_secret_key : ""),
  set: (typed: string) => (keys.stripe_secret_key = typed),
});
const errorFor = (name: string): string => {
  if (stripe.refused.setting === name) {
    return stripe.refused.message;
  }
  return payments.refused.setting === name ? payments.refused.message : "";
};
// The refusal that names no field, said above the step's buttons.
const refusal = computed(() => {
  if (stripe.refused.message && !stripe.refused.setting) {
    return stripe.refused.message;
  }
  return payments.refused.message && !payments.refused.setting ? payments.refused.message : "";
});

// ---- the check with Stripe, of the keys as typed
const checked = ref<StripeCheck | null>(null);
const checkError = ref("");
const checking = ref(false);
watch(
  () => [keys.stripe_publishable_key, keys.stripe_secret_key],
  () => {
    checked.value = null;
    checkError.value = "";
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

// ---- the fee, a percent typed with the reader's decimal mark
const fee = ref("");
const feeWrong = ref(false);
const decimalMark = computed(
  () => new Intl.NumberFormat(locale.value).formatToParts(1.5).find((p) => p.type === "decimal")?.value ?? ".",
);
function feeRead(s: string): number | null {
  const plain = s.trim().replace(decimalMark.value, ".");
  return /^\d+(\.\d+)?$/.test(plain) ? Number(plain) : null;
}
watch(fee, () => (feeWrong.value = false));

onMounted(async () => {
  await Promise.all([stripe.load(), payments.load()]);
  const on = payments.values.card_fee === true;
  fee.value = new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2, useGrouping: false }).format(
    on ? Number(payments.values.card_fee_percent ?? 0) : 0,
  );
});

const ready = computed(() => stripe.ready.value && payments.ready.value);
const busy = computed(() => stripe.busy.value || payments.busy.value || checking.value);
const loadError = computed(() => stripe.loadError.value || payments.loadError.value);

// Continue saves the keys, which the server checks with Stripe first, then the fee, and goes on once both are kept.
async function submit(): Promise<void> {
  const percent = feeRead(fee.value);
  if (percent === null) {
    feeWrong.value = true;
    return;
  }
  payments.values.card_fee = percent > 0;
  if (percent > 0) {
    payments.values.card_fee_percent = percent;
  }
  if (stripe.dirty.value.length > 0 && !(await stripe.save())) {
    return;
  }
  if (payments.dirty.value.length > 0 && !(await payments.save())) {
    return;
  }
  emit("done");
}
</script>

<template>
  <form novalidate @submit.prevent="submit">
    <h2 class="h3 mb-1">{{ t("setup.payments") }}</h2>
    <p class="small text-body-secondary mb-3">{{ t("setup.paymentsLead") }}</p>
    <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
    <div v-if="ready" class="border rounded-3 p-3 mb-3">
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
    <p class="small text-body-secondary mb-0">{{ t("setup.paymentsLater") }}</p>
    <div v-if="refusal" class="alert alert-danger mt-3 mb-0" role="alert">{{ refusal }}</div>
    <div class="d-flex flex-wrap align-items-center gap-2 mt-4 pt-3 border-top">
      <button type="button" class="btn btn-outline-secondary" @click="emit('back')">{{ t("setup.back") }}</button>
      <span class="ms-auto d-flex flex-wrap gap-2">
        <button type="button" class="btn btn-link" @click="emit('done')">{{ t("setup.skip") }}</button>
        <button type="submit" class="btn btn-primary" :disabled="!ready || busy">{{ t("setup.next") }}</button>
      </span>
    </div>
  </form>
</template>
