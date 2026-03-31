<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import type { PayMethod } from "@/features/portal-pay/api";
import DevCardField from "@/features/portal-pay/components/DevCardField.vue";
import StripeCardField from "@/features/portal-pay/components/StripeCardField.vue";
import { useBusinessStore } from "@/stores/business";

// The ways to pay as Stripe's Payment Element draws them, on the portal's Pay page and on the page an invoice's link
// opens alike: a tab for each way offered (method, the one chosen), a card's naming the fee it costs while it costs
// one (fee, "" for none), and under them the card's details, or what paying by bank account takes, and that both go
// straight to the provider. The card field is Stripe's own under Stripe (StripeCardField), told what is to be paid
// (amount, in minor units of currency), and BillCycle's under the development stand-in (DevCardField). Stripe's is
// kept while another tab is chosen, so a card typed into it is still there on coming back.
//
// ready is whether the field can make a token: the stand-in's at once, Stripe's once Stripe has drawn it. token() is
// the confirmation token the field makes of the card, null when it cannot make one, and the field has said why.
// refuse() marks the number refused, as a card the bank declined is, in the stand-in's field: Stripe's cannot be
// marked from the page, and the declined alert over it says it.
const method = defineModel<PayMethod>("method", { required: true });
const props = defineProps<{
  methods: PayMethod[];
  fee: string;
  provider: string;
  // Stripe's publishable key, "" under the stand-in.
  publishableKey: string;
  amount: number;
  currency: string;
  // The id of the heading that names the ways, which the tabs are a group under.
  labelledby: string;
}>();
const { t } = useI18n();
const business = useBusinessStore();
const dev = useTemplateRef<InstanceType<typeof DevCardField>>("dev");
const stripe = useTemplateRef<InstanceType<typeof StripeCardField>>("stripe");
const stripeOffered = computed(
  () => props.provider === "stripe" && props.publishableKey !== "" && props.methods.includes("card"),
);
const ready = computed(() => (props.provider === "dev" ? true : (stripe.value?.ready ?? false)));

async function token(): Promise<string | null> {
  if (props.provider === "dev") {
    return dev.value?.token() ?? null;
  }
  return (await stripe.value?.token()) ?? null;
}

defineExpose({ ready, token, refuse: (): void => dev.value?.refuse() });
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
    <DevCardField v-if="method === 'card' && provider === 'dev'" ref="dev" class="mt-3" />
    <StripeCardField
      v-if="stripeOffered"
      v-show="method === 'card'"
      ref="stripe"
      class="mt-3"
      :publishable-key="publishableKey"
      :amount="amount"
      :currency="currency"
    />
    <p v-if="method === 'bank_account'" class="small text-body-secondary mt-3 mb-0">
      <i class="bi bi-info-circle" aria-hidden="true"></i> {{ t("portalPay.bankClears") }}
    </p>
    <div class="bc-secure">
      <i class="bi bi-lock-fill" aria-hidden="true"></i>
      {{ t("portalPay.secure", { business: business.facts?.name ?? "" }) }}
    </div>
  </div>
</template>
