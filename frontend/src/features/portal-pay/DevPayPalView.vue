<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";

import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { answerForPayPal, getPayPalOrder, type PayPalAnswer } from "@/features/portal-pay/api";
import { leaveFor } from "@/utils/leave";
import { money } from "@/utils/money";

// PayPal's approval page on a development server, whose PayPal payments the stand-in takes (BILLING_PROVIDER=dev), at
// /stand-in/paypal/{token}, where paying with PayPal sends whoever pays: drawn by BillCycle as there is no PayPal to
// draw it, as DevBankWindow is the bank's window. It says who asks for how much, and for what; takes the PayPal account
// it is paid from, the stand-in's own to start; and gives the answers PayPal's page, and what PayPal does after it,
// would: Approve, Decline (PayPal declining it as it is captured), Leave pending (PayPal holding it back) and Cancel.
// Each sends the browser where PayPal would, back to the page that paid, at the address the server gave the order; an
// order answered already only goes back. An order the stand-in does not have, as it forgets them when the server
// stops, says so in the server's words.
//
// A PayPal account being saved (saving) is asked for in the same place, as PayPal's vault asks on its own page: it says
// who asks to charge the account, with nothing paid now, and its answers are Approve, Decline (PayPal refusing to save
// it) and Cancel, each sending the browser back to Payment methods.
const { t, locale } = useI18n();
const route = useRoute();
const ids = { payer: useId(), help: useId() };
const token = computed(() => String(route.params.token ?? ""));

const load = useLoad(() => getPayPalOrder(token.value));
const order = computed(() => load.data.value);
watch(token, () => void load.load(), { immediate: true });

const payer = ref("");
// The answer being sent, whose button waits; and once one is sent, the browser leaves, so every button stays off.
const sending = ref<PayPalAnswer | "">("");
const answering = useAction(async (answer: PayPalAnswer) => {
  sending.value = answer;
  try {
    leaveFor((await answerForPayPal(token.value, answer, payer.value.trim())).to);
  } catch (e) {
    sending.value = "";
    throw e;
  }
});

const asks = computed(() => {
  const o = order.value!;
  if (o.saving) {
    return o.business ? t("devPayPal.asksSave", { business: o.business }) : t("devPayPal.asksSaveNoName");
  }
  const said = { amount: money(o.amount, o.currency, locale.value), description: o.description };
  return o.business ? t("devPayPal.asks", { business: o.business, ...said }) : t("devPayPal.asksNoName", said);
});
// The answers, the first PayPal's own approval, then what PayPal may do once it is approved, then giving up. An
// account being saved is never left pending.
const ANSWERS: { answer: PayPalAnswer; kind: string }[] = [
  { answer: "approve", kind: "btn-primary" },
  { answer: "decline", kind: "btn-outline-secondary" },
  { answer: "pending", kind: "btn-outline-secondary" },
  { answer: "cancel", kind: "btn-outline-secondary" },
];
const answers = computed(() => (order.value?.saving ? ANSWERS.filter((a) => a.answer !== "pending") : ANSWERS));
</script>

<template>
  <BarePage>
    <div v-if="order" class="card bc-bare-card">
      <div class="card-body">
        <EntryHead
          icon="paypal"
          tone="primary"
          :title="order.saving ? t('devPayPal.saveTitle') : t('devPayPal.title')"
        />
        <template v-if="order.open">
          <p>{{ asks }}</p>
          <div class="mb-3">
            <label :for="ids.payer" class="form-label">{{ t("devPayPal.payer") }}</label>
            <input
              :id="ids.payer"
              v-model="payer"
              type="email"
              class="form-control"
              :placeholder="t('devPayPal.payerPlaceholder')"
              autocomplete="off"
              :aria-describedby="ids.help"
            />
            <div :id="ids.help" class="form-text">
              {{ order.saving ? t("devPayPal.payerHelpSave") : t("devPayPal.payerHelp") }}
            </div>
          </div>
          <div v-if="answering.error.value" class="alert alert-danger" role="alert">{{ answering.error.value }}</div>
          <div class="d-grid gap-2">
            <button
              v-for="a in answers"
              :key="a.answer"
              type="button"
              class="btn d-inline-flex align-items-center justify-content-center gap-2"
              :class="a.kind"
              :disabled="sending !== ''"
              @click="answering.run(a.answer)"
            >
              <span v-if="sending === a.answer" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
              {{ t(`devPayPal.${a.answer}`) }}
            </button>
          </div>
        </template>
        <template v-else>
          <p>{{ order.saving ? t("devPayPal.answeredSave") : t("devPayPal.answered") }}</p>
          <div v-if="answering.error.value" class="alert alert-danger" role="alert">{{ answering.error.value }}</div>
          <div class="d-grid">
            <button type="button" class="btn btn-primary" :disabled="sending !== ''" @click="answering.run('approve')">
              {{ t("devPayPal.back") }}
            </button>
          </div>
        </template>
        <p class="small text-body-secondary mt-3 mb-0">{{ t("devPayPal.note") }}</p>
      </div>
    </div>
    <div v-else-if="load.error.value" class="card bc-bare-card">
      <div class="card-body">
        <div class="alert alert-danger mb-0" role="alert">{{ load.error.value }}</div>
      </div>
    </div>
  </BarePage>
</template>
