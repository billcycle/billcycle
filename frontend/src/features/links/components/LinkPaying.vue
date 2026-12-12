<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { useLateEmit } from "@/composables/useLateEmit";
import { askAfterByLink, payByLink, type LinkPay, type LinkTried } from "@/features/links/api";
import type { PayMethod, PayWay } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import PayPalButton from "@/features/portal-pay/components/PayPalButton.vue";
import { NOT_APPROVED, usePayOnline } from "@/features/portal-pay/composables/usePayOnline";
import { declined } from "@/features/portal-pay/declined";
import { useBusinessStore } from "@/stores/business";
import { cardFee, feeTerms, payPalFee } from "@/utils/fees";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";
import { sentences } from "@/utils/lists";

// Paying the invoice a link opens, as the drawing's doc-link-invoice:paying has it, in place of the box that says what
// is owed: the amount, all that is owed to start, which can be changed to a part of it while Settings › Payments allows
// parts; PayPal's own button while PayPal is offered, with what PayPal's fee comes to under it, and "or" before the
// card form; the ways to pay as Stripe's Payment Element draws them (PayElement); what is paid, the fee the way chosen
// costs and what that comes to; and Pay, saying it. Under the last, what a card and PayPal add while they cost more,
// and that a bank account costs nothing while one is offered. The invoice of a customer whose processing fees are
// waived costs nothing more to pay, and its page says nothing of fees: no fee's line, and no way said to have none.
//
// PayPal's button leaves for PayPal's page, which sends whoever pays back to the link with ?paying=, as a bank's own
// page does: the page that opens the link hands the reference on (returning), with the way it was made (from), to be
// asked after at once, which captures it; or, back without having paid there, says nothing was charged (left).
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
  // The reference of a payment to ask after at once, "" for none, and the way it was made.
  returning?: string;
  from?: PayWay;
  // Whether whoever pays is back from PayPal's page without having paid there.
  left?: boolean;
}>();
const emit = defineEmits<{ paid: [tried: LinkTried]; changed: [] }>();
const tell = useLateEmit(emit);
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

// ---- the ways: PayPal while it is offered, and those of the card form
const palOffered = computed(() => props.pay.methods.includes("paypal"));
const fieldWays = computed(() => props.pay.methods.filter((m): m is PayMethod => m !== "paypal"));

// ---- the fee, which follows the way chosen in the form; PayPal's, under its button
const method = ref<PayMethod>(fieldWays.value[0] ?? "card");
const feeOn = computed(() => props.pay.card_fee.percent > 0 || props.pay.card_fee.fixed > 0);
const feeSaid = computed(() =>
  feeTerms(props.pay.card_fee.percent, props.pay.card_fee.fixed, props.pay.currency, locale.value),
);
const fee = computed(() =>
  method.value === "card" ? cardFee(props.pay.card_fee.percent, props.pay.card_fee.fixed, amount.value) : 0,
);
const total = computed(() => amount.value + fee.value);
const palFeeOn = computed(() => props.pay.paypal_fee.percent > 0 || props.pay.paypal_fee.fixed > 0);
const palFeeSaid = computed(() =>
  feeTerms(props.pay.paypal_fee.percent, props.pay.paypal_fee.fixed, props.pay.currency, locale.value),
);
const palFee = computed(() => payPalFee(props.pay.paypal_fee.percent, props.pay.paypal_fee.fixed, amount.value));
const bank = computed(() => fieldWays.value.includes("bank_account"));
// What a card and PayPal add and a bank account does not, while either is offered and costs more.
const feeNote = computed(() => {
  const card = feeOn.value && fieldWays.value.includes("card");
  const pal = palOffered.value && palFeeOn.value;
  let adds = "";
  if (card && pal) {
    adds = t("links.paying.cardAndPayPalAdd", { fee: feeSaid.value, paypal: palFeeSaid.value });
  } else if (card) {
    adds = t("links.paying.cardAdds", { fee: feeSaid.value });
  } else if (pal) {
    adds = t("links.paying.payPalAdds", { fee: palFeeSaid.value });
  }
  return adds ? sentences([adds, bank.value ? t("links.paying.bankNoFee") : ""]) : "";
});
// Between PayPal's button and the form: "or pay by card or bank account".
const orWords = computed(() =>
  fieldWays.value.length > 1 ? t("links.paying.or.both") : t(`links.paying.or.${fieldWays.value[0] ?? "card"}`),
);

// ---- paying
const element = useTemplateRef<InstanceType<typeof PayElement>>("element");
const paying = usePayOnline<LinkTried>(
  { paid: (tried) => tell("paid", tried), changed: () => tell("changed") },
  {
    pay: (choice) => payByLink(props.token, choice),
    askAfter: (reference) => askAfterByLink(props.token, reference),
    stripeKey: () => (props.pay.provider === "stripe" ? props.pay.publishable_key : ""),
  },
);
const bankOpen = ref(false);
watch(paying.waiting, (w) => (bankOpen.value = !!w));
watch(paying.declined, (code) => {
  const way = paying.method.value;
  if (code && code !== NOT_APPROVED && way !== "paypal") {
    element.value?.refuse(way);
  }
});
const leftPayPal = ref(false);
onMounted(() => {
  if (props.left) {
    leftPayPal.value = true;
  } else if (props.returning) {
    void paying.returned(props.returning, props.from ?? "card");
  }
});
const declinedSaid = computed(() =>
  declined(paying.declined.value, paying.method.value, props.pay.methods, feeOn.value),
);
// Pay can be pressed once there is something to pay, with the field of the way chosen ready to take it; PayPal's
// button, once there is something to pay.
const canPayPal = computed(() => amount.value > 0 && !wrong.value);
const canPay = computed(() => (element.value?.ready ?? false) && canPayPal.value);
function payNow(): void {
  if (!canPay.value || paying.busy.value) {
    return;
  }
  leftPayPal.value = false;
  const [paid, how] = [amount.value, method.value];
  void paying.pay(how, async () => {
    const token = await element.value?.token();
    return token ? { invoices: [props.number], amount: paid, method: how, token } : null;
  });
}
function payWithPayPal(): void {
  if (!canPayPal.value || paying.busy.value) {
    return;
  }
  leftPayPal.value = false;
  const paid = amount.value;
  void paying.pay("paypal", async () => ({ invoices: [props.number], amount: paid, method: "paypal", token: "" }));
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
      <div v-if="leftPayPal" class="alert alert-info d-flex gap-2 align-items-start mt-3 mb-0" role="status">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("portalPay.leftPayPal") }}</div>
      </div>
      <div v-if="declinedSaid" class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ declinedSaid.title }}</b> {{ declinedSaid.rest }}
        </div>
      </div>
      <template v-if="palOffered">
        <PayPalButton
          class="mt-3"
          :disabled="!canPayPal || paying.busy.value"
          :busy="paying.busy.value && paying.method.value === 'paypal'"
          @pay="payWithPayPal"
        />
        <p v-if="palFeeOn" class="small text-body-secondary text-center mt-2 mb-0">
          {{ t("links.paying.payPalFee", { fee: palFeeSaid, amount: say(palFee), total: say(amount + palFee) }) }}
        </p>
        <div v-if="fieldWays.length > 0" class="d-flex align-items-center gap-3 my-3 small text-body-secondary">
          <hr class="flex-grow-1 m-0" />
          <span class="text-nowrap">{{ orWords }}</span>
          <hr class="flex-grow-1 m-0" />
        </div>
      </template>
      <template v-if="fieldWays.length > 0">
        <PayElement
          ref="element"
          v-model:method="method"
          :class="{ 'mt-3': !palOffered }"
          :methods="fieldWays"
          :fee="feeOn ? feeSaid : ''"
          :fees-off="pay.fees_off"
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
          <div v-if="fee > 0 || !pay.fees_off" class="bc-row-line">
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
      </template>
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
        <div class="flex-grow-1 min-w-0">
          {{ paying.method.value === "paypal" ? t("portalPay.processingPayPal") : t("portalPay.processing") }}
        </div>
      </div>
      <button
        v-if="fieldWays.length > 0"
        type="button"
        class="btn btn-primary w-100 mt-2 d-inline-flex align-items-center justify-content-center gap-2"
        :disabled="!canPay || paying.busy.value"
        @click="payNow"
      >
        <template v-if="paying.busy.value && paying.method.value !== 'paypal'">
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("portalPay.paying") }}
        </template>
        <template v-else>{{ t("portalPay.pay", { amount: say(total) }) }}</template>
      </button>
      <p v-if="feeNote && fieldWays.length > 0" class="small text-body-secondary mt-3 mb-0">{{ feeNote }}</p>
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
