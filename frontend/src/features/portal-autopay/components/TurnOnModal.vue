<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { agreeAutopay, getAutopay, type Autopay, type ChargeOn } from "@/features/portal-autopay/api";
import AgreedWords from "@/features/portal-autopay/components/AgreedWords.vue";
import { CHARGE_ONS, useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import { useSaveMethod } from "@/features/portal-methods/composables/useSaveMethod";
import { useSavePayPal, type PayPalBack } from "@/features/portal-methods/composables/useSavePayPal";
import { notSaved, payPalNotSaved } from "@/features/portal-methods/declined";
import type { PayMethod, SavedMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import PayPalButton from "@/features/portal-pay/components/PayPalButton.vue";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import { expired, expiry, wayOf } from "@/features/portal-pay/saved";
import type { SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore } from "@/stores/business";
import { feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";

// Turning autopay on, as the drawing's portal-subscription:turning has it: what autopay pays, starting with the
// subscription's next invoice, or its first; the card, bank account or PayPal account it charges, chosen in the
// drawing's rows: a new card or bank account, typed into Stripe's Payment Element (BillCycle's own fields under the
// development stand-in) and saved for autopay with nothing charged; a new PayPal account, while autopay may charge one
// and none is saved, which PayPal's own page saves; or one saved already, each a row above them (not drawn: the
// drawing's customer has none); When it charges, the day each invoice is issued or its due date, unless an Admin fixes
// one; and What you agree to, the words the server keeps as the agreement, which follow the method and the day. A
// customer whose processing fees are waived reads nothing of fees here, not even that a way has none.
//
// A new card whose bank wants it approved opens the bank's window as Payment methods does, with this one put away
// while it is open. Words that changed while the window was open (Settings, or the card fee) come back from the server
// as they are now, and are shown in their place, to be read and agreed to again.
//
// PayPal's row, chosen, says PayPal opens in place of the field, and has PayPal's button (not drawn: Payment methods'
// window for a PayPal account has it so) under what is agreed to, in place of Turn on autopay, which leaves for PayPal's
// page with the day and the words agreed to, kept by the server until the account is saved. PayPal sends the customer
// back to the subscription's page (back), which the window asks after as Payment methods does: the account saved turns
// autopay on with it, as agreed, and the page says so; one not saved, or given up on PayPal's page, opens the window
// again with PayPal chosen, saying why. Words that changed meanwhile are said so, and autopay is read again for the
// words as they are now.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ autopay: Autopay; sub: SubscriptionPage; business: string; back?: PayPalBack | null }>();
const emit = defineEmits<{ changed: [a: Autopay] }>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot(open);
const { t, locale } = useI18n();
const words = useAutopayWords();
const toasts = usePageToasts();
const ids = { when: useId(), ways: useId(), with: useId() };

const a = computed(() => props.autopay);
const first = computed(() => props.sub.status === "scheduled");

// PAYPAL is the choice of a new PayPal account, which PayPal's own page saves.
const PAYPAL = -1;
// choice is the saved method autopay is to charge, by its ID, or 0 for a new card or bank account, or PAYPAL; day is the
// day it charges.
const choice = ref(0);
const day = ref<ChargeOn>("issued");
const tab = ref<PayMethod>("card");
// shown are the words the server sent in place of those the page had, once they had changed.
const shown = ref("");
const element = useTemplateRef<InstanceType<typeof PayElement>>("element");
const bankOpen = ref(false);
// The window is away while the bank's is over the page, and comes back unless the card is saved. It opens again with
// PayPal chosen (palBack) once the customer is back from PayPal's page with no account saved.
let away = false;
let palBack = false;

// The words follow the choice: a saved method's own, a new PayPal account's, and for a new card or bank account those
// for either, which name a PayPal account too while one could be saved, as the drawing's do.
const wordsFor = (c: number): string => (c === PAYPAL ? "paypal" : c ? String(c) : "either");
const said = computed(() => shown.value || a.value.words[wordsFor(choice.value)]?.[day.value] || "");

const amount = (minor: number): string => money(minor, props.sub.currency, locale.value);
const subWords = useSubscriptionWords();
// pays is what autopay pays, from the next invoice; one billing a quote's setup with it says so, and what each after it
// comes to: "…starting with the first: $679.00, with the setup from the quote. After that, $79.00 a month."
const pays = computed(() => {
  const next = props.sub.next;
  if (!next) {
    return t("portalAutopay.pays");
  }
  if (next.lines.some((l) => l.once)) {
    const said = {
      amount: amount(next.total),
      each: subWords.amountPer(props.sub.amount, props.sub.currency, props.sub),
    };
    return first.value ? t("portalAutopay.paysFirstSetup", said) : t("portalAutopay.paysNextSetup", said);
  }
  return first.value
    ? t("portalAutopay.paysFirst", { amount: amount(next.total) })
    : t("portalAutopay.paysNext", { amount: amount(next.total) });
});
const feeOn = computed(() => a.value.card_fee.percent > 0 || a.value.card_fee.fixed > 0);
const feeSaid = computed(() =>
  feeTerms(a.value.card_fee.percent, a.value.card_fee.fixed, a.value.currency, locale.value),
);
const palFeeOn = computed(() => a.value.paypal_fee.percent > 0 || a.value.paypal_fee.fixed > 0);
const palFeeSaid = computed(() =>
  feeTerms(a.value.paypal_fee.percent, a.value.paypal_fee.fixed, a.value.currency, locale.value),
);

// The rows to choose from, as Pay has them: each saved one autopay may charge, "Visa ••4242" over "Expires 12/30 ·
// saved", or "PayPal" over its address, with what it costs beside it, but a card that has run out, as Pay offers none;
// then a new card or bank account, when one can be saved, and a new PayPal account, while autopay may charge one and
// none is saved, as a customer saves one at most, each with who keeps it and what it costs under it. Nothing new is
// offered while Settings › Customer portal has saving payment methods turned off, as saving it would be refused.
const facts = useBusinessStore();
const usable = computed(() => a.value.methods.filter((m) => !expired(m)));
// The ways the field saves: a card and a bank account, but never PayPal, whose account PayPal's own page saves.
const fieldWays = computed(() => a.value.kinds.filter((k): k is PayMethod => k !== "paypal"));
const offersNew = computed(() => facts.portal.save_methods && a.value.ready && fieldWays.value.length > 0);
const offersPayPal = computed(
  () =>
    facts.portal.save_methods &&
    a.value.kinds.includes("paypal") &&
    !a.value.methods.some((m) => m.method === "paypal"),
);
const savedLine = (m: SavedMethod): string => {
  if (m.method === "paypal") {
    return t("portalPay.savedPayPal", { email: m.email });
  }
  return m.method === "card" && expiry(m) ? t("portalPay.savedCard", { expiry: expiry(m) }) : t("portalPay.savedBank");
};
const feeTag = (m: SavedMethod): string => {
  switch (m.method) {
    case "card":
      return feeOn.value ? t("portalPay.feeTag", { fee: feeSaid.value }) : "";
    case "paypal":
      return palFeeOn.value ? t("portalPay.feeTag", { fee: palFeeSaid.value }) : "";
    default:
      return a.value.fees_off ? "" : t("portalPay.noFee");
  }
};
const banks = computed(() => fieldWays.value.includes("bank_account"));
const newTitle = computed(() => {
  if (usable.value.length > 0) {
    return banks.value ? t("portalAutopay.newMethod") : t("portalAutopay.newCard");
  }
  return banks.value ? t("portalAutopay.newWays") : t("portalAutopay.newCards");
});
const newSub = computed(() => {
  if (!feeOn.value || !fieldWays.value.includes("card")) {
    return t("portalAutopay.newSub");
  }
  return banks.value
    ? t("portalAutopay.newSubFee", { fee: feeSaid.value })
    : t("portalAutopay.newSubCardFee", { fee: feeSaid.value });
});
const payPalSub = computed(() =>
  palFeeOn.value ? t("portalAutopay.newPayPalSubFee", { fee: palFeeSaid.value }) : t("portalAutopay.newPayPalSub"),
);

// ---- agreeing
const problem = ref("");
const agreeing = ref(false);
async function done(now: Autopay): Promise<void> {
  away = false;
  open.value = false;
  toasts.success(t("portalAutopay.turnedOn", { method: now.method ? words.method(now.method) : "" }));
  tell("changed", now);
}
function changedWords(now: string): void {
  if (now) {
    shown.value = now;
  }
}

const saving = useSaveMethod(
  {
    saved: async () => done(await getAutopay()),
    changed: async () => tell("changed", await getAutopay()),
    away: () => {
      away = true;
      open.value = false;
    },
    back: () => {
      if (away) {
        open.value = true;
      }
    },
    wordsChanged: changedWords,
    seen: () => open.value,
  },
  () => (a.value.provider === "stripe" ? a.value.publishable_key : ""),
);
watch(saving.waiting, (w) => (bankOpen.value = !!w));
watch(saving.declined, (code) => {
  if (code && code !== NOT_APPROVED) {
    element.value?.refuse(saving.method.value);
  }
});
// ---- saving a PayPal account, on PayPal's page
// Back from it saved, autopay is on with it, as the server agreed once the account was saved.
const savingPal = useSavePayPal({
  saved: async () => done(await getAutopay()),
  changed: async () => tell("changed", await getAutopay()),
  back: () => {
    if (!open.value) {
      palBack = true;
      open.value = true;
    }
  },
  seen: () => open.value,
});
// A card the bank declined, or a PayPal account PayPal did not save, said with what else there is to try.
const notSavedSaid = computed(
  () =>
    notSaved(saving.declined.value, saving.method.value) ??
    payPalNotSaved(savingPal.declined.value, offersNew.value ? fieldWays.value : []),
);

// Each time it opens, it starts from what autopay is now: the first saved method it may charge, or a new one, a card
// or bank account before a PayPal account, as the drawing's rows come, and the day the customer chose, with the words
// that follow them. Back from the bank's window with no card saved, it comes back as it was put away, with what was
// chosen and typed, and why. Back from PayPal's page with no account saved, PayPal is chosen, and why is kept.
watch(open, (now) => {
  if (!now) {
    return;
  }
  if (away) {
    away = false;
    return;
  }
  const back = palBack;
  palBack = false;
  choice.value = back ? PAYPAL : (usable.value[0]?.id ?? (offersNew.value || !offersPayPal.value ? 0 : PAYPAL));
  day.value = a.value.charge_on;
  tab.value = fieldWays.value[0] ?? "card";
  shown.value = "";
  problem.value = "";
  saving.forget();
  if (!back) {
    savingPal.forget();
  }
});
watch([choice, day], () => (shown.value = ""));
const busy = computed(() => agreeing.value || saving.busy.value || savingPal.busy.value);
const canAgree = computed(() => !!said.value && (choice.value !== 0 || (element.value?.ready ?? false)));

async function submit(): Promise<void> {
  if (!canAgree.value || busy.value) {
    return;
  }
  problem.value = "";
  const agreed = { charge_on: day.value, words: said.value };
  if (choice.value === PAYPAL) {
    await savingPal.start(agreed, props.sub.id);
    return;
  }
  if (choice.value === 0) {
    await saving.save(tab.value, 0, async () => (await element.value?.token()) ?? null, agreed);
    return;
  }
  agreeing.value = true;
  try {
    await done(await agreeAutopay(choice.value, agreed));
  } catch (e) {
    problem.value = whyNot(e);
    if (isRefusal(e, "words_changed") && typeof e.details.words === "string") {
      changedWords(e.details.words);
    }
  } finally {
    agreeing.value = false;
  }
}

// The customer back from PayPal's page is asked after as the window is made: the account saved, or why it was not.
watch(
  () => props.back,
  (b) => {
    if (b?.left) {
      savingPal.cancelled();
    } else if (b) {
      void savingPal.returned(b.saving);
    }
  },
  { immediate: true },
);
</script>

<template>
  <BaseModal v-model:open="open" :title="t('portalAutopay.turnOnTitle', { name: sub.name })" @submit="submit">
    <p>{{ pays }}</p>
    <div v-if="savingPal.left.value" class="alert alert-info d-flex gap-2 align-items-start mb-3" role="status">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t("portalMethods.leftPayPal") }}</div>
    </div>
    <div v-if="notSavedSaid" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ notSavedSaid.title }}</b> {{ notSavedSaid.rest }}
      </div>
    </div>
    <div
      v-if="usable.length > 0 || offersNew || offersPayPal"
      class="d-grid gap-2 mb-3"
      role="radiogroup"
      :aria-label="t('portalAutopay.payWith')"
    >
      <label v-for="m in usable" :key="m.id" class="bc-method" :class="{ on: choice === m.id }">
        <input
          v-model="choice"
          class="form-check-input flex-none m-0"
          type="radio"
          :name="ids.with"
          :value="m.id"
          :aria-label="words.method(m)"
        />
        <BrandMark :way="wayOf(m)" />
        <span class="grow">
          <span class="d-block fw-semibold">{{ words.method(m) }}</span>
          <span class="d-block small text-body-secondary" :class="{ 'text-break': m.method === 'paypal' }">{{
            savedLine(m)
          }}</span>
        </span>
        <span class="small text-body-secondary text-nowrap">{{ feeTag(m) }}</span>
      </label>
      <label v-if="offersNew" class="bc-method" :class="{ on: choice === 0 }">
        <input
          v-model="choice"
          class="form-check-input flex-none m-0"
          type="radio"
          :name="ids.with"
          :value="0"
          :aria-label="newTitle"
        />
        <span class="bc-brand" aria-hidden="true"><i class="bi bi-credit-card"></i></span>
        <span class="grow">
          <span class="d-block fw-semibold">{{ newTitle }}</span>
          <span class="d-block small text-body-secondary">{{ newSub }}</span>
        </span>
      </label>
      <label v-if="offersPayPal" class="bc-method" :class="{ on: choice === PAYPAL }">
        <input
          v-model="choice"
          class="form-check-input flex-none m-0"
          type="radio"
          :name="ids.with"
          :value="PAYPAL"
          :aria-label="t('portalAutopay.newPayPal')"
        />
        <BrandMark :way="{ method: 'paypal', reference: '' }" />
        <span class="grow">
          <span class="d-block fw-semibold">{{ t("portalAutopay.newPayPal") }}</span>
          <span class="d-block small text-body-secondary">{{ payPalSub }}</span>
        </span>
      </label>
    </div>
    <template v-if="choice === 0 && offersNew">
      <span :id="ids.ways" class="visually-hidden">{{ t("portalAutopay.ways") }}</span>
      <PayElement
        ref="element"
        v-model:method="tab"
        :methods="fieldWays"
        :fee="feeOn ? feeSaid : ''"
        :fees-off="a.fees_off"
        :provider="a.provider"
        :publishable-key="a.publishable_key"
        :amount="0"
        :currency="a.currency"
        :labelledby="ids.ways"
        saving
      />
      <p class="small text-body-secondary d-flex gap-2 mt-2 mb-0">
        <i class="bi bi-lock-fill flex-none mt-1" aria-hidden="true"></i><span>{{ t("portalAutopay.savedFor") }}</span>
      </p>
    </template>
    <p v-else-if="choice === PAYPAL" class="small text-body-secondary mb-0">
      {{ business ? t("portalMethods.payPalOpens", { business }) : t("portalMethods.payPalOpensNoName") }}
    </p>
    <p v-else class="small text-body-secondary mb-0">{{ t("portalAutopay.nothingCharged") }}</p>
    <fieldset class="mt-3">
      <legend class="form-label fs-6">{{ t("portalAutopay.when") }}</legend>
      <p v-if="a.fixed" class="small mb-0">
        {{
          business
            ? t(`portalAutopay.fixed.${a.charge_on}`, { business })
            : t(`portalAutopay.fixedNoName.${a.charge_on}`)
        }}
      </p>
      <div v-else class="small">
        <div v-for="d in CHARGE_ONS" :key="d" class="form-check">
          <input
            :id="`${ids.when}-${d}`"
            v-model="day"
            class="form-check-input"
            type="radio"
            :name="ids.when"
            :value="d"
          />
          <label class="form-check-label" :for="`${ids.when}-${d}`">
            {{ words.choice(d, sub.next, first, sub.today).label
            }}<span v-if="sub.next" class="text-body-secondary text-nowrap">
              · {{ words.choice(d, sub.next, first, sub.today).when }}</span
            >
          </label>
        </div>
      </div>
    </fieldset>
    <div class="border rounded-3 bg-body-tertiary p-3 small mt-3" data-test="agree">
      <div class="fw-semibold mb-1">
        <i class="bi bi-shield-check text-success me-1" aria-hidden="true"></i>{{ t("portalAutopay.agree") }}
      </div>
      <AgreedWords :words="said" />
    </div>
    <div
      v-if="problem || saving.problem.value || savingPal.problem.value"
      class="alert alert-danger small d-flex gap-2 align-items-start mt-3 mb-0"
      role="alert"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ problem || saving.problem.value || savingPal.problem.value }}</div>
    </div>
    <template v-if="choice === PAYPAL">
      <div class="d-grid mt-3">
        <PayPalButton
          :label="t('portalMethods.saveWithPayPal')"
          :disabled="!canAgree"
          :busy="savingPal.busy.value"
          @pay="submit"
        />
      </div>
      <p class="small text-body-secondary d-flex gap-2 mt-2 mb-0">
        <i class="bi bi-box-arrow-up-right flex-none mt-1" aria-hidden="true"></i>
        <span>{{ business ? t("portalMethods.payPalBack", { business }) : t("portalMethods.payPalBackNoName") }}</span>
      </p>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalAutopay.cancel") }}
      </button>
      <button
        v-if="choice !== PAYPAL"
        type="submit"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="!canAgree || busy"
      >
        <template v-if="busy">
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("portalAutopay.turningOn") }}
        </template>
        <template v-else>{{ t("portalAutopay.turnOn") }}</template>
      </button>
    </template>
  </BaseModal>
  <DevBankWindow
    v-if="a.provider === 'dev'"
    v-model:open="bankOpen"
    saving
    :business="business"
    @answer="saving.answer"
  />
</template>
