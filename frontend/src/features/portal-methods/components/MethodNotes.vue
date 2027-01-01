<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

// Good to know, under the saved methods, as the drawing has it: where card and bank details go, and a PayPal sign-in,
// that a method is saved here or when autopay is turned on, and paying saves none, that autopay uses one at a time,
// that a bank account is checked once (while bank accounts can be saved, bank) and then has no fee, which is said only
// while a card or PayPal costs the customer one (fees), as their fees may be waived, how a PayPal account is saved,
// with the fee added to each payment with it (paypalFee, "" for none), and what removing the business at PayPal does,
// and what removing one does. PayPal is spoken of while a PayPal account can be saved or one is (paypal). The fee is
// said as the business's, as Settings › Payments words it, where the drawing's "It adds 3.5%" could be read as
// PayPal's.
defineProps<{ business: string; bank: boolean; fees: boolean; paypal: boolean; paypalFee: string }>();
const { t } = useI18n();
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("portalMethods.goodToKnow") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <ul class="list-unstyled d-grid gap-3 mb-0 small">
        <li class="d-flex gap-2">
          <i class="bi bi-lock-fill flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{
            business
              ? t(paypal ? "portalMethods.notes.securePayPal" : "portalMethods.notes.secure", { business })
              : t(paypal ? "portalMethods.notes.securePayPalNoName" : "portalMethods.notes.secureNoName")
          }}</span>
        </li>
        <li class="d-flex gap-2">
          <i class="bi bi-plus-circle flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ paypal ? t("portalMethods.notes.wherePayPal") : t("portalMethods.notes.where") }}</span>
        </li>
        <li class="d-flex gap-2">
          <i class="bi bi-arrow-repeat flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ t("portalMethods.notes.autopay") }}</span>
        </li>
        <li v-if="bank" class="d-flex gap-2">
          <i class="bi bi-bank flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ fees ? t("portalMethods.notes.bank") : t("portalMethods.notes.bankChecked") }}</span>
        </li>
        <li v-if="paypal" class="d-flex gap-2">
          <i class="bi bi-paypal flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{
            business
              ? t(paypalFee ? "portalMethods.notes.payPalFee" : "portalMethods.notes.payPal", {
                  business,
                  fee: paypalFee,
                })
              : t(paypalFee ? "portalMethods.notes.payPalFeeNoName" : "portalMethods.notes.payPalNoName", {
                  fee: paypalFee,
                })
          }}</span>
        </li>
        <li class="d-flex gap-2">
          <i class="bi bi-x-circle flex-none mt-1 text-primary" aria-hidden="true"></i>
          <span>{{ t("portalMethods.notes.remove") }}</span>
        </li>
      </ul>
    </div>
  </div>
</template>
