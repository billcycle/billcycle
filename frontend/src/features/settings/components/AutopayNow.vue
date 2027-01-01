<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { sentences } from "@/utils/lists";

// Under the switch that lets autopay charge bank accounts (Settings › Autopay & retries), or saved PayPal accounts
// (Settings › Payments): how many customers' autopay charges one now, as the server counts them; nothing until it has.
//
// Turning the switch off pauses the autopay of every one of them, which nothing else would say until their invoices
// went unpaid. So with that not saved yet (stops), it says in amber what saving it does to them, while whoever turned
// it off can still think again.
const props = defineProps<{ kind: "bank_account" | "paypal"; n: number | null; stops: boolean }>();
const { t, locale } = useI18n();

const warns = computed(() => props.stops && !!props.n);
const said = computed(() => {
  const n = props.n ?? 0;
  const now = t(`autopaySettings.now.${props.kind}`, { n: new Intl.NumberFormat(locale.value).format(n) }, n);
  return warns.value ? sentences([now, t("autopaySettings.nowStops")]) : now;
});
</script>

<template>
  <div
    v-if="n !== null"
    class="small mt-2"
    :class="warns ? 'text-warning-emphasis' : 'text-body-secondary'"
    role="status"
    data-test="autopay-now"
  >
    <i v-if="warns" class="bi bi-exclamation-triangle-fill me-1" aria-hidden="true"></i>{{ said }}
  </div>
</template>
