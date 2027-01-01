<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

// PayPal's own button, as the drawing draws it: gold, with PayPal's wordmark, on the portal's Pay page and on the page
// an invoice's link opens alike, and in Payment methods' window that saves a PayPal account. It is BillCycle's, not
// PayPal's script: pressing it pays, or saves, and the server answers with PayPal's page, which the browser then opens.
// A screen reader hears what it does ("Pay with PayPal", unless label says otherwise: "Save with PayPal"), as the
// wordmark says nothing. While the payment is being made, or the account saved, it waits, with a spinner beside the
// wordmark.
defineProps<{ disabled?: boolean; busy?: boolean; label?: string }>();
const emit = defineEmits<{ pay: [] }>();
const { t } = useI18n();
</script>

<template>
  <button
    type="button"
    class="btn bc-portal-paypal w-100"
    :aria-label="label || t('payPal.button')"
    :aria-busy="busy || undefined"
    :disabled="disabled || busy"
    @click="emit('pay')"
  >
    <span v-if="busy" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
    <i v-else class="bi bi-paypal" aria-hidden="true"></i>
    <span aria-hidden="true"
      >{{ t("payPal.wordmark.pay") }}<span class="bc-portal-pal">{{ t("payPal.wordmark.pal") }}</span></span
    >
  </button>
</template>
