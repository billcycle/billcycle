<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

// The card field on a server whose payments the development stand-in takes (BILLING_PROVIDER=dev): BillCycle's own,
// drawn as Stripe's Payment Element draws its card tab, as there is no Stripe to draw it. What is typed makes the
// stand-in's confirmation token in the browser, ctok_dev_<number>_<MM>_<YYYY>, as Stripe's field makes one that stands
// for the card (services/payments/devpay); nothing about a development card is secret. Its test cards are Stripe's:
// 4242 4242 4242 4242 pays, 4000 0000 0000 9995 is declined for want of money, and 4000 0025 0000 3155 asks for the
// bank's approval.
//
// token() is the token for what is typed, or null with each field that is wrong marked, and why said under it.
// refuse() marks the card number as one the bank declined, as the drawing's declined state does, until it is changed.
const { t } = useI18n();
const ids = { number: useId(), expiry: useId(), cvc: useId(), zip: useId(), brands: useId() };
const BRANDS = ["VISA", "MC", "AMEX", "DISC"];

const number = ref("");
const expiry = ref("");
const cvc = ref("");
const zip = ref("");
const wrong = reactive({ number: "", expiry: "", cvc: "", zip: "" });
// The number the bank declined, while it is still the one typed.
const refused = ref<string | null>(null);
const declined = computed(() => refused.value !== null && refused.value === number.value);

// luhn is whether digits pass the check every card number passes.
function luhn(digits: string): boolean {
  let sum = 0;
  for (let i = 0; i < digits.length; i++) {
    let d = Number(digits[digits.length - 1 - i]);
    if (i % 2 === 1) {
      d *= 2;
      if (d > 9) {
        d -= 9;
      }
    }
    sum += d;
  }
  return sum % 10 === 0;
}

// expires reads MM / YY as the month and the year, or null; a card is good until its month ends.
function expires(typed: string): { month: number; year: number } | null {
  const m = /^(\d{2})\s*\/\s*(\d{2})$/.exec(typed.trim());
  if (!m) {
    return null;
  }
  const month = Number(m[1]);
  return month >= 1 && month <= 12 ? { month, year: 2000 + Number(m[2]) } : null;
}

function token(now = new Date()): string | null {
  const digits = number.value.replace(/\s+/g, "");
  wrong.number = /^\d{12,19}$/.test(digits) && luhn(digits) ? "" : t("devCard.numberWrong");
  const until = expires(expiry.value);
  const thisMonth = now.getFullYear() * 12 + now.getMonth() + 1;
  if (!until) {
    wrong.expiry = t("devCard.expiryWrong");
  } else {
    wrong.expiry = until.year * 12 + until.month < thisMonth ? t("devCard.expired") : "";
  }
  wrong.cvc = /^\d{3,4}$/.test(cvc.value.trim()) ? "" : t("devCard.cvcWrong");
  wrong.zip = /^\d{5}$/.test(zip.value.trim()) ? "" : t("devCard.zipWrong");
  if (!until || wrong.number || wrong.expiry || wrong.cvc || wrong.zip) {
    return null;
  }
  return `ctok_dev_${digits}_${String(until.month).padStart(2, "0")}_${until.year}`;
}

function refuse(): void {
  refused.value = number.value;
}

defineExpose({ token, refuse });
</script>

<template>
  <div>
    <div class="bc-cardno mb-2">
      <label class="form-label" :for="ids.number">
        <span class="d-flex align-items-center justify-content-between gap-2">
          {{ t("devCard.number") }}
          <span :id="ids.brands" class="d-inline-flex gap-1" role="img" :aria-label="t('devCard.brands')">
            <span v-for="b in BRANDS" :key="b" class="bc-brand" aria-hidden="true">{{ b }}</span>
          </span>
        </span>
      </label>
      <input
        :id="ids.number"
        v-model="number"
        class="form-control"
        :class="{ 'is-invalid': wrong.number || declined }"
        inputmode="numeric"
        autocomplete="cc-number"
        placeholder="1234 1234 1234 1234"
      />
      <div v-if="wrong.number" class="invalid-feedback">{{ wrong.number }}</div>
    </div>
    <div class="row g-2">
      <div class="col-6">
        <label class="form-label" :for="ids.expiry">{{ t("devCard.expiry") }}</label>
        <input
          :id="ids.expiry"
          v-model="expiry"
          class="form-control"
          :class="{ 'is-invalid': wrong.expiry }"
          inputmode="numeric"
          autocomplete="cc-exp"
          :placeholder="t('devCard.expiryPlaceholder')"
        />
        <div v-if="wrong.expiry" class="invalid-feedback">{{ wrong.expiry }}</div>
      </div>
      <div class="col-6">
        <label class="form-label" :for="ids.cvc">{{ t("devCard.cvc") }}</label>
        <input
          :id="ids.cvc"
          v-model="cvc"
          class="form-control"
          :class="{ 'is-invalid': wrong.cvc }"
          inputmode="numeric"
          autocomplete="cc-csc"
          :placeholder="t('devCard.cvcPlaceholder')"
        />
        <div v-if="wrong.cvc" class="invalid-feedback">{{ wrong.cvc }}</div>
      </div>
    </div>
    <div class="mt-2">
      <label class="form-label" :for="ids.zip">{{ t("devCard.zip") }}</label>
      <input
        :id="ids.zip"
        v-model="zip"
        class="form-control"
        :class="{ 'is-invalid': wrong.zip }"
        inputmode="numeric"
        autocomplete="postal-code"
        placeholder="12345"
      />
      <div v-if="wrong.zip" class="invalid-feedback">{{ wrong.zip }}</div>
    </div>
  </div>
</template>
