<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { SentPaying } from "@/features/invoices/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";

// The editor's How they can pay, as the drawing has it: a tick for each way an invoice in its currency can be paid
// online, as Settings › Payments has it, with what it costs the customer, and one for a check or a bank transfer, whose
// money staff record; then, under a rule, the switch that lets this one be paid in parts, while Settings lets customers
// pay one. Everything is on to start, as Settings has it, and what is turned off is turned off for this invoice alone.
//
// With every tick off it says to leave one on, which the server asks for too. An invoice paid by check alone is not paid
// online at all, so the switch has nothing to let: staff record a part of it as they always can.
const props = defineProps<{
  // The ways the invoice can be paid online and their fees, whatever it has turned off.
  paying: SentPaying;
  currency: string;
  // The smallest part a customer may pay online, in minor units; 0 while Settings › Payments lets them pay none.
  least: number;
  // What the server refused of the ticks, "" for nothing.
  error: string;
}>();
// The ways turned off, which may name one not offered now: it is kept, for when it is.
const off = defineModel<string[]>("off", { required: true });
const parts = defineModel<boolean>("parts", { required: true });

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const id = useId();

const BY_HAND = "by_hand";
const ways = computed(() => {
  const p = props.paying;
  const terms = (percent: number, fixed: number) =>
    percent > 0 || fixed > 0 ? feeTerms(percent, fixed, props.currency, locale.value) : "";
  const card = p.methods.includes("card") ? terms(p.fee_percent, p.fee_fixed) : "";
  const paypal = p.methods.includes("paypal") ? terms(p.paypal_fee_percent, p.paypal_fee_fixed) : "";
  // A bank account is said to cost nothing beside a way that costs something, as the sheet says it.
  const label = (way: string): string => {
    switch (way) {
      case "card":
        return card ? t("invoices.howTheyPay.cardFee", { fee: card }) : t("invoices.howTheyPay.card");
      case "paypal":
        return paypal ? t("invoices.howTheyPay.paypalFee", { fee: paypal }) : t("invoices.howTheyPay.paypal");
      case BY_HAND:
        return t("invoices.howTheyPay.byHand");
      default:
        return card || paypal ? t("invoices.howTheyPay.bankNoFee") : t("invoices.howTheyPay.bank");
    }
  };
  return [...p.methods, BY_HAND].map((way) => ({ way, label: label(way), on: !off.value.includes(way) }));
});
const online = computed(() => ways.value.some((w) => w.on && w.way !== BY_HAND));
const wrong = computed(() => props.error || (ways.value.some((w) => w.on) ? "" : t("invoices.howTheyPay.none")));
function turn(way: string, on: boolean): void {
  off.value = on ? off.value.filter((w) => w !== way) : [...off.value, way];
}
// A least of one minor unit is none set, as Settings › Payments has it: a part of any amount.
const partsLabel = computed(() =>
  props.least > 1
    ? t("invoices.howTheyPay.parts", { amount: money(props.least, props.currency, locale.value) })
    : t("invoices.howTheyPay.partsAny"),
);
</script>

<template>
  <div class="card" data-test="how-they-pay">
    <div class="card-header">
      <div class="min-w-0">
        <h2 :id="`${id}-title`">{{ t("invoices.howTheyPay.title") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <div role="group" :aria-labelledby="`${id}-title`" :aria-describedby="wrong ? `${id}-wrong` : undefined">
        <div v-for="w in ways" :key="w.way" class="form-check">
          <input
            :id="`${id}-${w.way}`"
            class="form-check-input"
            :class="{ 'is-invalid': wrong }"
            type="checkbox"
            :checked="w.on"
            @change="turn(w.way, ($event.target as HTMLInputElement).checked)"
          />
          <label class="form-check-label text-body" :for="`${id}-${w.way}`">{{ w.label }}</label>
        </div>
      </div>
      <div v-if="wrong" :id="`${id}-wrong`" class="small text-danger mt-2" role="alert">{{ wrong }}</div>
      <template v-if="least > 0">
        <hr class="my-3" />
        <div class="form-check form-switch">
          <input
            :id="`${id}-parts`"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :checked="parts && online"
            :disabled="!online"
            :aria-describedby="`${id}-parts-help`"
            @change="parts = ($event.target as HTMLInputElement).checked"
          />
          <label class="form-check-label" :for="`${id}-parts`">{{ partsLabel }}</label>
          <div :id="`${id}-parts-help`" class="form-text mt-0">
            <I18nT keypath="invoices.howTheyPay.partsHelp" scope="global">
              <template #settings>
                <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-payments' }">{{
                  t("invoices.howTheyPay.settings")
                }}</RouterLink>
                <template v-else>{{ t("invoices.howTheyPay.settings") }}</template>
              </template>
            </I18nT>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>
