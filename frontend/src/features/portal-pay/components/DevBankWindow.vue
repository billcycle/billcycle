<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";

// The customer's bank, on a server whose payments the development stand-in takes (BILLING_PROVIDER=dev): the window a
// real bank opens over the Pay page when it wants a payment approved, with a code or its app, drawn by BillCycle as
// there is no bank to draw it. Approve and Refuse are its answers (answer); a window closed with neither answers null,
// and approves nothing. Stripe's test cards ending 3155 and 3184 open it, and over Payment methods it asks for a card
// being saved to be approved (saving), with nothing to pay (amount "").
const open = defineModel<boolean>("open", { required: true });
withDefaults(defineProps<{ amount?: string; business: string; saving?: boolean }>(), { amount: "", saving: false });
const emit = defineEmits<{ answer: [approve: boolean | null] }>();
const { t } = useI18n();

let answered = false;
function say(approve: boolean): void {
  answered = true;
  emit("answer", approve);
  open.value = false;
}
function closed(): void {
  if (!answered) {
    emit("answer", null);
  }
  answered = false;
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="saving ? t('devBank.titleSaving') : t('devBank.title')"
    size="sm"
    @submit="say(true)"
    @closed="closed"
  >
    <p>{{ saving ? t("devBank.asksSaving", { business }) : t("devBank.asks", { business, amount }) }}</p>
    <p class="small text-body-secondary mb-0">{{ t("devBank.note") }}</p>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" @click="say(false)">{{ t("devBank.refuse") }}</button>
      <button type="submit" class="btn btn-primary">{{ t("devBank.approve") }}</button>
    </template>
  </BaseModal>
</template>
