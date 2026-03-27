<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import type { PayMethod } from "@/features/portal-pay/api";
import DevCardField from "@/features/portal-pay/components/DevCardField.vue";
import { useBusinessStore } from "@/stores/business";

// The ways to pay as Stripe's Payment Element draws them, on the portal's Pay page and on the page an invoice's link
// opens alike: a tab for each way offered (method, the one chosen), a card's naming the fee it costs while it costs
// one (fee, "" for none), and under them the card's details, or what paying by bank account takes, and that both go
// straight to the provider. Under the development stand-in the card field is BillCycle's own (DevCardField); Stripe's
// comes next, and until then there is no card field to type into.
//
// token() is the confirmation token the field made of the card, null until it is typed whole; refuse() marks the
// number refused, as a card the bank declined is.
const method = defineModel<PayMethod>("method", { required: true });
defineProps<{
  methods: PayMethod[];
  fee: string;
  provider: string;
  // The id of the heading that names the ways, which the tabs are a group under.
  labelledby: string;
}>();
const { t } = useI18n();
const business = useBusinessStore();
const card = useTemplateRef<InstanceType<typeof DevCardField>>("card");

defineExpose({
  token: (): string | null => card.value?.token() ?? null,
  refuse: (): void => card.value?.refuse(),
});
</script>

<template>
  <div class="bc-payel">
    <div class="bc-paytabs" role="radiogroup" :aria-labelledby="labelledby">
      <label v-for="m in methods" :key="m" class="bc-paytab" :class="{ on: method === m }">
        <input v-model="method" class="visually-hidden" type="radio" :value="m" />
        <i class="bi" :class="m === 'card' ? 'bi-credit-card' : 'bi-bank'" aria-hidden="true"></i>
        {{ t(`portalPay.methods.${m}`) }}
        <span class="fw-normal small">
          {{ m === "card" && fee ? t("portalPay.feeTag", { fee }) : t("portalPay.noFee") }}
        </span>
      </label>
    </div>
    <DevCardField v-if="method === 'card' && provider === 'dev'" ref="card" class="mt-3" />
    <p v-if="method === 'bank_account'" class="small text-body-secondary mt-3 mb-0">
      <i class="bi bi-info-circle" aria-hidden="true"></i> {{ t("portalPay.bankClears") }}
    </p>
    <div class="bc-secure">
      <i class="bi bi-lock-fill" aria-hidden="true"></i>
      {{ t("portalPay.secure", { business: business.facts?.name ?? "" }) }}
    </div>
  </div>
</template>
