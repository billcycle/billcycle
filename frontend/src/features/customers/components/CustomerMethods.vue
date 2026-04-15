<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import { useAction } from "@/composables/useAction";
import { type Kept, type KeptMethod, removeKept } from "@/features/payments/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { expired, expiry, wayOf } from "@/features/portal-pay/saved";
import { useToastsStore } from "@/stores/toasts";

// A customer's Payment methods tab, as the drawing's card has it: the cards and bank accounts they saved in the portal,
// the newest first, each with its mark and its name ("Visa ••4242"), and under them a card's expiry, who saved it and
// the payment provider that keeps it. A card that has run out is chipped Expired, as nothing charges it any more. Staff
// never add one, as the card's line says; a role that may charge them (removable) may remove one, which takes it off
// the customer at the payment provider too, says so, and has the page read them again (removed). Asking the customer
// for one and autopay join when autopay is built.
const props = defineProps<{ slug: string; kept: Kept; removable: boolean }>();
const emit = defineEmits<{ removed: [] }>();
const { t, te } = useI18n();
const words = usePaymentWords();
const toasts = useToastsStore();

const name = (m: KeptMethod): string => words.how(wayOf(m));
const provider = (): string => {
  const key = `customers.methods.providers.${props.kept.provider}`;
  return te(key) ? t(key) : props.kept.provider;
};
function line(m: KeptMethod): string {
  const said = { who: m.saved_by, provider: provider() };
  if (m.method === "bank_account") {
    return t("customers.methods.bankLine", said);
  }
  const until = expiry(m);
  if (!until) {
    return t("customers.methods.savedLine", said);
  }
  return t(expired(m) ? "customers.methods.expiredLine" : "customers.methods.cardLine", { ...said, expiry: until });
}

// The one being removed, which spins while it is, with every Remove off meanwhile.
const removing = ref<number | null>(null);
const remove = useAction(async (m: KeptMethod) => {
  removing.value = m.id;
  try {
    await removeKept(props.slug, m.id);
  } finally {
    removing.value = null;
  }
  toasts.success(t("customers.methods.removed", { method: name(m) }));
  emit("removed");
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.paymentMethods") }}</h2>
        <p class="bc-sub">{{ t("customers.methods.sub") }}</p>
      </div>
    </div>
    <div v-if="remove.error.value" class="alert alert-danger m-3 mb-0" role="alert">{{ remove.error.value }}</div>
    <ul v-if="kept.saved.length > 0" class="list-group list-group-flush">
      <li v-for="m in kept.saved" :key="m.id" class="list-group-item d-flex flex-wrap align-items-center gap-3 py-3">
        <BrandMark :way="wayOf(m)" />
        <div class="flex-grow-1 min-w-0 bc-saved-line">
          <div class="d-flex flex-wrap align-items-center gap-2">
            <span class="fw-semibold">{{ name(m) }}</span>
            <BaseChip v-if="expired(m)" tone="danger" icon="exclamation-circle">{{
              t("customers.methods.expired")
            }}</BaseChip>
          </div>
          <div class="small text-body-secondary">{{ line(m) }}</div>
        </div>
        <button
          v-if="removable"
          type="button"
          class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
          :disabled="removing !== null"
          :aria-label="t('customers.methods.removeThis', { method: name(m) })"
          @click="remove.run(m)"
        >
          <span v-if="removing === m.id" class="spinner-border spinner-border-sm" aria-hidden="true"></span
          >{{ t("customers.methods.remove") }}
        </button>
      </li>
    </ul>
    <p v-else class="text-body-secondary small m-0 p-3">{{ t("customers.methods.none") }}</p>
  </div>
</template>
