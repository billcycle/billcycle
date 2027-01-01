<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import type { PayMethod } from "@/features/portal-pay/api";
import DevBankField from "@/features/portal-pay/components/DevBankField.vue";
import DevCardField from "@/features/portal-pay/components/DevCardField.vue";
import StripeField from "@/features/portal-pay/components/StripeField.vue";
import { useBusinessStore } from "@/stores/business";

// The ways to pay as Stripe's Payment Element draws them, on the portal's Pay page and on the page an invoice's link
// opens alike: a tab for each way offered (method, the one chosen), a card's naming the fee it costs while it costs
// one (fee, "" for none), and one that costs none saying so, but to a customer whose fees are waived (feesOff), who is
// told nothing of fees; and under them the field of the way chosen, and that what is typed into it goes straight to
// the provider. A bank account's says how it is given, and that it takes days to clear. Under Stripe each field is
// Stripe's own (StripeField), told what is to be paid (amount, in minor units of currency), and opened the first time
// its way is chosen; it is kept while another tab is chosen, so that a card typed into it is still there on coming
// back. Under the development stand-in each is BillCycle's (DevCardField, DevBankField). On Payment methods it saves the
// card or the account rather than paying (saving), and Stripe's fields are opened to save, with nothing to pay.
//
// ready is whether the field of the way chosen can make a token: the stand-in's at once, Stripe's once Stripe has
// drawn it. token() is the confirmation token that field makes, null when it cannot make one, and the field has said
// why. refuse(way) marks what was paid with by way as refused, as a card the bank declined is, in the stand-in's
// fields: Stripe's cannot be marked from the page, and the declined alert over them says it.
const method = defineModel<PayMethod>("method", { required: true });
const props = withDefaults(
  defineProps<{
    methods: PayMethod[];
    fee: string;
    provider: string;
    // Stripe's publishable key, "" under the stand-in.
    publishableKey: string;
    amount: number;
    currency: string;
    // The id of the heading that names the ways, which the tabs are a group under.
    labelledby: string;
    saving?: boolean;
    feesOff?: boolean;
  }>(),
  { saving: false, feesOff: false },
);
const { t } = useI18n();
const ids = { ways: useId() };
const business = useBusinessStore();
const devCard = useTemplateRef<InstanceType<typeof DevCardField>>("devCard");
const devBank = useTemplateRef<InstanceType<typeof DevBankField>>("devBank");
const stripeCard = useTemplateRef<InstanceType<typeof StripeField>>("stripeCard");
const stripeBank = useTemplateRef<InstanceType<typeof StripeField>>("stripeBank");
const dev = computed(() => props.provider === "dev");

// Stripe's fields opened so far, each once its way is first chosen while Stripe takes the payments.
const opened = reactive<Record<PayMethod, boolean>>({ card: false, bank_account: false });
watch(
  () => [method.value, props.provider, props.publishableKey, props.methods] as const,
  ([m, provider, key, methods]) => {
    if (provider === "stripe" && key !== "" && methods.includes(m)) {
      opened[m] = true;
    }
  },
  { immediate: true },
);
const stripeField = () => (method.value === "card" ? stripeCard.value : stripeBank.value);
const ready = computed(() => (dev.value ? true : (stripeField()?.ready ?? false)));

async function token(): Promise<string | null> {
  if (dev.value) {
    return (method.value === "card" ? devCard.value?.token() : devBank.value?.token()) ?? null;
  }
  return (await stripeField()?.token()) ?? null;
}

function refuse(way: PayMethod): void {
  (way === "card" ? devCard.value : devBank.value)?.refuse();
}

defineExpose({ ready, token, refuse });
</script>

<template>
  <div class="bc-payel">
    <div class="bc-paytabs" role="radiogroup" :aria-labelledby="labelledby">
      <label v-for="m in methods" :key="m" class="bc-paytab" :class="{ on: method === m }">
        <input v-model="method" class="visually-hidden" type="radio" :name="ids.ways" :value="m" />
        <i class="bi" :class="m === 'card' ? 'bi-credit-card' : 'bi-bank'" aria-hidden="true"></i>
        {{ t(`portalPay.methods.${m}`) }}
        <span v-if="!feesOff" class="fw-normal small">
          {{ m === "card" && fee ? t("portalPay.feeTag", { fee }) : t("portalPay.noFee") }}
        </span>
      </label>
    </div>
    <DevCardField v-if="dev && method === 'card'" ref="devCard" class="mt-3" />
    <StripeField
      v-if="opened.card"
      v-show="method === 'card'"
      ref="stripeCard"
      class="mt-3"
      method="card"
      :publishable-key="publishableKey"
      :amount="amount"
      :currency="currency"
      :saving="saving"
    />
    <p v-if="method === 'bank_account'" class="small text-body-secondary mt-3 mb-2">
      {{ dev ? t("portalPay.bankTyped") : t("portalPay.bankSignIn") }}
    </p>
    <DevBankField v-if="dev && method === 'bank_account'" ref="devBank" class="mb-2" />
    <StripeField
      v-if="opened.bank_account"
      v-show="method === 'bank_account'"
      ref="stripeBank"
      class="mb-2"
      method="bank_account"
      :publishable-key="publishableKey"
      :amount="amount"
      :currency="currency"
      :saving="saving"
    />
    <p v-if="method === 'bank_account'" class="small text-body-secondary mb-0">
      <i class="bi bi-info-circle" aria-hidden="true"></i> {{ t("portalPay.bankClears") }}
    </p>
    <div class="bc-secure">
      <i class="bi bi-lock-fill" aria-hidden="true"></i>
      {{
        business.facts?.name ? t("portalPay.secure", { business: business.facts.name }) : t("portalPay.secureNoName")
      }}
    </div>
  </div>
</template>
