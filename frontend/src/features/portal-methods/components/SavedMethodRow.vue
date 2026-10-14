<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { SavedMethod } from "@/features/portal-pay/api";
import { endsSoon, expired, expiry, wayOf } from "@/features/portal-pay/saved";
import { shortDay } from "@/utils/dates";

// A saved card, bank account or PayPal account on Payment methods, as the drawing's row has it: its mark and its name
// ("Visa ••4242", "PayPal"), a card's expiry and when it was saved under them, or that it is a US bank account, or a
// PayPal account's address, which may break across lines at a narrow width; then Replace, while another card or bank
// account can be saved (replaceable), and Remove, which spins while it removes (removing). A PayPal account has no
// Replace, as one is saved at most: it is removed, and another added. A card that has run out is chipped Expired, as
// no page offers to pay with it any more. off turns both buttons off: while staff view the portal, or while one is
// being removed.
//
// The one autopay charges (autopay) is chipped Autopay, and says what it pays in place of when it was saved ("Expires
// 04/28 · pays Website care"); its Remove is off, saying why, as the server refuses to remove it until autopay moves. A
// card that runs out this month or next is chipped Expires soon, before Autopay, as the drawing's card expiring has it,
// and when autopay charges it has Replace alone, as there: replacing it is what is asked, and Remove could only say why
// it is off.
// A PayPal account's line is always its address and when it was saved; the one autopay charges says under it what it
// pays and its next charge (next), as the drawing's PayPal on autopay has it.
const props = defineProps<{
  method: SavedMethod;
  replaceable: boolean;
  off: boolean;
  removing: boolean;
  autopay: boolean;
  pays: string;
  next?: string;
}>();
const emit = defineEmits<{ replace: []; remove: [] }>();
const { t } = useI18n();
const words = usePaymentWords();
const way = computed(() => wayOf(props.method));
const name = computed(() => words.how(way.value));
const gone = computed(() => expired(props.method));
const soon = computed(() => endsSoon(props.method));
const paypal = computed(() => props.method.method === "paypal");
const replaceAlone = computed(() => props.autopay && soon.value && !gone.value && props.replaceable && !paypal.value);
const line = computed(() => {
  const day = shortDay(props.method.saved_at);
  if (paypal.value) {
    return t("portalMethods.payPalLine", { email: props.method.email, day });
  }
  const pays = props.autopay ? props.pays : "";
  if (props.method.method === "bank_account") {
    return pays ? t("portalMethods.bankPays", { pays }) : t("portalMethods.bankLine", { day });
  }
  const until = expiry(props.method);
  if (!until) {
    return pays ? t("portalMethods.paysLine", { pays }) : t("portalMethods.savedLine", { day });
  }
  if (pays) {
    return t(gone.value ? "portalMethods.expiredPays" : "portalMethods.cardPays", { expiry: until, pays });
  }
  return t(gone.value ? "portalMethods.expiredLine" : "portalMethods.cardLine", { expiry: until, day });
});
</script>

<template>
  <div class="bc-method flex-wrap">
    <BrandMark :way="way" />
    <div class="grow">
      <div class="fw-semibold d-flex flex-wrap align-items-center gap-2">
        {{ name }}
        <BaseChip v-if="gone" tone="danger" icon="exclamation-circle">{{ t("portalMethods.expired") }}</BaseChip>
        <BaseChip v-else-if="soon" tone="warning" icon="exclamation-circle">{{
          t("portalMethods.expiresSoon")
        }}</BaseChip>
        <BaseChip v-if="autopay" tone="primary" icon="arrow-repeat">{{ t("portalMethods.autopay") }}</BaseChip>
      </div>
      <div class="small text-body-secondary" :class="{ 'text-break': paypal }">{{ line }}</div>
      <div v-if="paypal && autopay && next" class="small text-body-secondary">{{ next }}</div>
    </div>
    <div class="d-flex flex-wrap gap-2">
      <button
        v-if="replaceable && !paypal"
        type="button"
        class="btn btn-outline-secondary btn-sm"
        :disabled="off"
        :aria-label="t('portalMethods.replaceTitle', { method: name })"
        @click="emit('replace')"
      >
        {{ t("portalMethods.replace") }}
      </button>
      <button
        v-if="!replaceAlone"
        type="button"
        class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
        :disabled="off || autopay"
        :title="autopay ? t(`portalMethods.autopayUses.${method.method}`) : undefined"
        :aria-label="t('portalMethods.removeThis', { method: name })"
        @click="emit('remove')"
      >
        <span v-if="removing" class="spinner-border spinner-border-sm" aria-hidden="true"></span
        >{{ t("portalMethods.remove") }}
      </button>
    </div>
  </div>
</template>
