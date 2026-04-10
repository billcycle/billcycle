<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

// The bank account field on a server whose payments the development stand-in takes (BILLING_PROVIDER=dev): BillCycle's
// own, as there is no Stripe to sign in to a bank through. It takes the account's routing and account numbers, as
// Stripe's form for typing them does, and makes the stand-in's confirmation token of them in the browser,
// ctok_dev_bank_<routing>_<account> (services/payments/devpay); nothing about a development account is secret. Its test
// accounts are Stripe's, at the test bank's routing number, 110000000: 000123456789 clears and 000222222227 is returned
// for want of money, each when the payment's events on the development server say so.
//
// token() is the token for what is typed, or null with each number that is wrong marked, and why said under it.
// refuse() marks both numbers as ones the provider could not use, until either is changed.
const { t } = useI18n();
const ids = { routing: useId(), account: useId() };

const routing = ref("");
const account = ref("");
const wrong = reactive({ routing: "", account: "" });
const typed = computed(() => `${routing.value.trim()}_${account.value.trim()}`);
// The numbers the provider could not use, while they are still the ones typed.
const refused = ref<string | null>(null);
const declined = computed(() => refused.value !== null && refused.value === typed.value);

// aba is whether nine digits pass the check every US routing number passes.
function aba(digits: string): boolean {
  const d = [...digits].map(Number);
  return (3 * (d[0]! + d[3]! + d[6]!) + 7 * (d[1]! + d[4]! + d[7]!) + d[2]! + d[5]! + d[8]!) % 10 === 0;
}

function token(): string | null {
  const r = routing.value.trim();
  const a = account.value.trim();
  wrong.routing = /^\d{9}$/.test(r) && aba(r) ? "" : t("devBankAccount.routingWrong");
  wrong.account = /^\d{4,17}$/.test(a) ? "" : t("devBankAccount.accountWrong");
  return wrong.routing || wrong.account ? null : `ctok_dev_bank_${r}_${a}`;
}

function refuse(): void {
  refused.value = typed.value;
}

defineExpose({ token, refuse });
</script>

<template>
  <div class="row g-2">
    <div class="col-6">
      <label class="form-label" :for="ids.routing">{{ t("devBankAccount.routing") }}</label>
      <input
        :id="ids.routing"
        v-model="routing"
        class="form-control"
        :class="{ 'is-invalid': wrong.routing || declined }"
        inputmode="numeric"
        autocomplete="off"
        placeholder="123456789"
      />
      <div v-if="wrong.routing" class="invalid-feedback">{{ wrong.routing }}</div>
    </div>
    <div class="col-6">
      <label class="form-label" :for="ids.account">{{ t("devBankAccount.account") }}</label>
      <input
        :id="ids.account"
        v-model="account"
        class="form-control"
        :class="{ 'is-invalid': wrong.account || declined }"
        inputmode="numeric"
        autocomplete="off"
        placeholder="000123456789"
      />
      <div v-if="wrong.account" class="invalid-feedback">{{ wrong.account }}</div>
    </div>
  </div>
</template>
