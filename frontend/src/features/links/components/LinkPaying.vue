<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { askAfterByLink, payByLink, type LinkPay, type LinkTried } from "@/features/links/api";
import type { PayMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import { NOT_APPROVED, usePayOnline } from "@/features/portal-pay/composables/usePayOnline";
import { declined } from "@/features/portal-pay/declined";
import { useBusinessStore } from "@/stores/business";
import { cardFee, feeTerms } from "@/utils/fees";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// Paying the invoice a link opens, as the drawing's doc-link-invoice:paying has it, in place of the box that says what
// is owed: the amount, all that is owed to start, which can be changed to a part of it while Settings › Payments allows
// parts; the ways to pay as Stripe's Payment Element draws them (PayElement); what is paid, the fee the way chosen
// costs and what that comes to; and Pay, saying it. Under the last, what a card adds while it costs more, and that a
// bank account costs nothing while one is offered. The drawing's PayPal waits for PayPal.
//
// Pay pays as the portal's Pay page does (usePayOnline), through the link: a card the bank declines is said plainly
// above the ways to pay, with the number marked, and a payment the bank wants approved opens the bank's window over the
// page (Stripe's, or under the stand-in DevBankWindow), and is asked after once it is answered. A bank whose approval
// is a page of its own sends whoever pays back to the link with ?paying= and the payment's reference, which the page
// that opens the link hands on (returning), to be asked after at once. Once a payment is made the page is told (paid),
// with where its receipt went; when the server refused what was paid because what is owed has changed, the page is told
// to read the invoice again (changed).
const props = defineProps<{
  token: string;
  // The invoice's number, which the box is headed with.
  number: string;
  pay: LinkPay;
  // The reference of a payment to ask after at once, "" for none.
  returning?: string;
}>();
const emit = defineEmits<{ paid: [tried: LinkTried]; changed: [] }>();
const { t, locale } = useI18n();
const business = useBusinessStore();
const ids = { amount: useId(), help: useId(), how: useId() };

const say = (minor: number): string => money(minor, props.pay.currency, locale.value);
const symbol = computed(() => currencySymbol(props.pay.currency, locale.value));

// ---- what is paid: all that is owed, or a part of it while parts are allowed
const parts = computed(() => props.pay.least > 0);
const typed = ref(moneyTyped(props.pay.owed, props.pay.currency, locale.value));
const read = computed(() => parseMoney(typed.value, props.pay.currency, locale.value));
const amount = computed(() => (parts.value ? (read.value ?? 0) : props.pay.owed));
// The amount typed, said wrong: not an amount, less than the least, or more than is owed.
const wrong = computed(() => {
  if (!parts.value) {
    return "";
  }
  if (read.value === null) {
    return t("portalPay.partUnread");
  }
  if (read.value < props.pay.least) {
    return t("portalPay.partLeast", { amount: say(props.pay.least) });
  }
  return read.value > props.pay.owed ? t("links.paying.more", { amount: say(props.pay.owed) }) : "";
});
const help = computed(() =>
  props.pay.least > 1
    ? t("links.paying.balanceLeast", { balance: say(props.pay.owed), least: say(props.pay.least) })
    : t("links.paying.balance", { balance: say(props.pay.owed) }),
);

// ---- the fee, which follows the way chosen
const method = ref<PayMethod>(props.pay.methods[0] ?? "card");
const feeOn = computed(() => props.pay.card_fee.percent > 0 || props.pay.card_fee.fixed > 0);
const feeSaid = computed(() =>
  feeTerms(props.pay.card_fee.percent, props.pay.card_fee.fixed, props.pay.currency, locale.value),
);
const fee = computed(() =>
  method.value === "card" ? cardFee(props.pay.card_fee.percent, props.pay.card_fee.fixed, amount.value) : 0,
);
const total = computed(() => amount.value + fee.value);
const bank = computed(() => props.pay.methods.includes("bank_account"));
// What a card adds and a bank account does not, while a card costs more.
const feeNote = computed(() =>
  feeOn.value
    ? [t("links.paying.cardAdds", { fee: feeSaid.value }), bank.value ? t("links.paying.bankNoFee") : ""]
        .filter(Boolean)
        .join(" ")
    : "",
);

// ---- paying
const element = useTemplateRef<InstanceType<typeof PayElement>>("element");
const paying = usePayOnline<LinkTried>(
  { paid: (tried) => emit("paid", tried), changed: () => emit("changed") },
  {
    pay: (choice) => payByLink(props.token, choice),
    askAfter: (reference) => askAfterByLink(props.token, reference),
    stripeKey: () => (props.pay.provider === "stripe" ? props.pay.publishable_key : ""),
  },
);
const bankOpen = ref(false);
watch(paying.waiting, (w) => (bankOpen.value = !!w));
watch(paying.declined, (code) => {
  if (code && code !== NOT_APPROVED) {
    element.value?.refuse(paying.method.value);
  }
});
onMounted(() => {
  if (props.returning) {
    void paying.returned(props.returning);
  }
});
const declinedSaid = computed(() =>
  declined(paying.declined.value, paying.method.value, props.pay.methods, feeOn.value),
);
// Pay can be pressed once there is something to pay, by card, with the card field ready to take it.
const canPay = computed(
  () => (element.value?.ready ?? false) && method.value === "card" && amount.value > 0 && !wrong.value,
);
function payNow(): void {
  if (!canPay.value || paying.busy.value) {
    return;
  }
  const [paid, how] = [amount.value, method.value];
  void paying.pay(how, async () => {
    const token = await element.value?.token();
    return token ? { invoices: [props.number], amount: paid, method: how, token } : null;
  });
}
</script>

<template>
  <div class="card">
    <div class="card-body">
      <div class="bc-label">{{ t("links.paying.title", { number }) }}</div>
      <template v-if="parts">
        <label :for="ids.amount" class="form-label fw-semibold mt-2 mb-1">{{ t("links.paying.amount") }}</label>
        <div class="input-group" :class="{ 'has-validation': wrong }">
          <span class="input-group-text">{{ symbol }}</span>
          <input
            :id="ids.amount"
            v-model="typed"
            class="form-control text-end"
            :class="{ 'is-invalid': wrong }"
            inputmode="decimal"
            :aria-describedby="ids.help"
          />
        </div>
        <div :id="ids.help" class="form-text" :class="{ 'text-danger': wrong }">{{ wrong || help }}</div>
      </template>
      <h2 :id="ids.how" class="visually-hidden">{{ t("portalPay.how") }}</h2>
      <div v-if="declinedSaid" class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ declinedSaid.title }}</b> {{ declinedSaid.rest }}
        </div>
      </div>
      <PayElement
        ref="element"
        v-model:method="method"
        class="mt-3"
        :methods="pay.methods"
        :fee="feeOn ? feeSaid : ''"
        :provider="pay.provider"
        :publishable-key="pay.publishable_key"
        :amount="total"
        :currency="pay.currency"
        :labelledby="ids.how"
      />
      <div class="mt-3">
        <div class="bc-row-line">
          <span class="text-body-secondary">{{ t("links.paying.invoice") }}</span>
          <span class="text-end">{{ say(amount) }}</span>
        </div>
        <div class="bc-row-line">
          <span class="text-body-secondary">
            {{
              method === "card"
                ? feeOn
                  ? t("portalPay.feeLine", { fee: feeSaid })
                  : t("portalPay.methods.card")
                : t("portalPay.bankLine")
            }}
          </span>
          <span class="text-end">{{ fee > 0 ? say(fee) : t("portalPay.noFeeLine") }}</span>
        </div>
        <div class="bc-row-line">
          <span
            ><b>{{ t("links.paying.youPay") }}</b></span
          >
          <span class="text-end"
            ><b>{{ say(total) }}</b></span
          >
        </div>
      </div>
      <div
        v-if="paying.problem.value"
        class="alert alert-danger small d-flex gap-2 align-items-start mt-3 mb-0"
        role="alert"
      >
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ paying.problem.value }}</div>
      </div>
      <div
        v-if="paying.processing.value"
        class="alert alert-info small d-flex gap-2 align-items-start mt-3 mb-0"
        role="status"
      >
        <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("portalPay.processing") }}</div>
      </div>
      <button
        type="button"
        class="btn btn-primary w-100 mt-3 d-inline-flex align-items-center justify-content-center gap-2"
        :disabled="!canPay || paying.busy.value"
        @click="payNow"
      >
        <template v-if="paying.busy.value">
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("portalPay.paying") }}
        </template>
        <template v-else>{{ t("portalPay.pay", { amount: say(total) }) }}</template>
      </button>
      <p v-if="feeNote" class="small text-body-secondary mt-3 mb-0">{{ feeNote }}</p>
    </div>
    <DevBankWindow
      v-if="pay.provider === 'dev'"
      v-model:open="bankOpen"
      :amount="say(total)"
      :business="business.facts?.name ?? ''"
      @answer="paying.answer"
    />
  </div>
</template>
