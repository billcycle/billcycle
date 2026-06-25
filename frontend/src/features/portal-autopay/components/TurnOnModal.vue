<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { agreeAutopay, getAutopay, type Autopay, type ChargeOn } from "@/features/portal-autopay/api";
import AgreedWords from "@/features/portal-autopay/components/AgreedWords.vue";
import { CHARGE_ONS, useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import { useSaveMethod } from "@/features/portal-methods/composables/useSaveMethod";
import { notSaved } from "@/features/portal-methods/declined";
import type { PayMethod, SavedMethod } from "@/features/portal-pay/api";
import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";
import PayElement from "@/features/portal-pay/components/PayElement.vue";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import { expired, expiry, wayOf } from "@/features/portal-pay/saved";
import type { SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useToastsStore } from "@/stores/toasts";
import { feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";

// Turning autopay on, as the drawing's portal-subscription:turning has it: what autopay pays, starting with the
// subscription's next invoice, or its first; the card or bank account it charges, chosen in the drawing's rows: a new
// one, typed into Stripe's Payment Element (BillCycle's own fields under the development stand-in) and saved for autopay
// with nothing charged, or one saved already, each a row above it (not drawn: the drawing's customer has none); When it
// charges, the day each invoice is issued or its due date, unless an Admin fixes one; and What you agree to, the words
// the server keeps as the agreement, which follow the method and the day. PayPal's row waits for its own work.
//
// A new card whose bank wants it approved opens the bank's window as Payment methods does, with this one put away
// while it is open. Words that changed while the window was open (Settings, or the card fee) come back from the server
// as they are now, and are shown in their place, to be read and agreed to again.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ autopay: Autopay; sub: SubscriptionPage; business: string }>();
const emit = defineEmits<{ changed: [a: Autopay] }>();
const { t, locale } = useI18n();
const words = useAutopayWords();
const toasts = useToastsStore();
const ids = { when: useId(), ways: useId() };

const a = computed(() => props.autopay);
const first = computed(() => props.sub.status === "scheduled");

// choice is the saved method autopay is to charge, by its ID, or 0 for a new one; day is the day it charges.
const choice = ref(0);
const day = ref<ChargeOn>("issued");
const tab = ref<PayMethod>("card");
// shown are the words the server sent in place of those the page had, once they had changed.
const shown = ref("");
const element = useTemplateRef<InstanceType<typeof PayElement>>("element");
const bankOpen = ref(false);
// The window is away while the bank's is over the page, and comes back unless the card is saved.
let away = false;

const said = computed(
  () => shown.value || a.value.words[choice.value ? String(choice.value) : "either"]?.[day.value] || "",
);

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

// The rows to choose from, as Pay has them: each saved one autopay may charge, "Visa ••4242" over "Expires 12/30 ·
// saved", with what it costs beside it, but a card that has run out, as Pay offers none; then a new one, when one can be
// saved, with who keeps it and what a card costs under it.
const usable = computed(() => a.value.methods.filter((m) => !expired(m)));
// The ways the field saves: a card and a bank account, but never PayPal, whose account PayPal's own page saves.
const fieldWays = computed(() => a.value.kinds.filter((k) => k !== "paypal"));
const offersNew = computed(() => a.value.ready && fieldWays.value.length > 0);
const savedLine = (m: SavedMethod) =>
  m.method === "card" && expiry(m) ? t("portalPay.savedCard", { expiry: expiry(m) }) : t("portalPay.savedBank");
const feeTag = (m: SavedMethod) =>
  m.method !== "card" ? t("portalPay.noFee") : feeOn.value ? t("portalPay.feeTag", { fee: feeSaid.value }) : "";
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

// ---- agreeing
const problem = ref("");
const agreeing = ref(false);
async function done(now: Autopay): Promise<void> {
  away = false;
  open.value = false;
  toasts.success(t("portalAutopay.turnedOn", { method: now.method ? words.method(now.method) : "" }));
  emit("changed", now);
}
function changedWords(now: string): void {
  if (now) {
    shown.value = now;
  }
}

const saving = useSaveMethod(
  {
    saved: async () => done(await getAutopay()),
    changed: async () => emit("changed", await getAutopay()),
    away: () => {
      away = true;
      open.value = false;
    },
    back: () => {
      if (away) {
        away = false;
        open.value = true;
      }
    },
    wordsChanged: changedWords,
  },
  () => (a.value.provider === "stripe" ? a.value.publishable_key : ""),
);
watch(saving.waiting, (w) => (bankOpen.value = !!w));
watch(saving.declined, (code) => {
  if (code && code !== NOT_APPROVED) {
    element.value?.refuse(saving.method.value);
  }
});
const notSavedSaid = computed(() => notSaved(saving.declined.value, saving.method.value));

// Each time it opens, it starts from what autopay is now: the first saved method it may charge, or a new one, and the
// day the customer chose, with the words that follow them.
watch(open, (now) => {
  if (!now || away) {
    return;
  }
  choice.value = usable.value[0]?.id ?? 0;
  day.value = a.value.charge_on;
  tab.value = fieldWays.value[0] ?? "card";
  shown.value = "";
  problem.value = "";
  saving.forget();
});
watch([choice, day], () => (shown.value = ""));
const busy = computed(() => agreeing.value || saving.busy.value);
const canAgree = computed(() => !!said.value && (choice.value !== 0 || (element.value?.ready ?? false)));

async function submit(): Promise<void> {
  if (!canAgree.value || busy.value) {
    return;
  }
  problem.value = "";
  const agreed = { charge_on: day.value, words: said.value };
  if (choice.value === 0) {
    await saving.save(tab.value, 0, async () => (await element.value?.token()) ?? null, agreed);
    return;
  }
  agreeing.value = true;
  try {
    await done(await agreeAutopay(choice.value, agreed));
  } catch (e) {
    problem.value = errorMessage(e);
    if (isRefusal(e, "words_changed") && typeof e.details.words === "string") {
      changedWords(e.details.words);
    }
  } finally {
    agreeing.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('portalAutopay.turnOnTitle', { name: sub.name })" @submit="submit">
    <p>{{ pays }}</p>
    <div v-if="notSavedSaid" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ notSavedSaid.title }}</b> {{ notSavedSaid.rest }}
      </div>
    </div>
    <div
      v-if="usable.length > 0 || offersNew"
      class="d-grid gap-2 mb-3"
      role="radiogroup"
      :aria-label="t('portalAutopay.payWith')"
    >
      <label v-for="m in usable" :key="m.id" class="bc-method" :class="{ on: choice === m.id }">
        <input
          v-model="choice"
          class="form-check-input flex-none m-0"
          type="radio"
          :value="m.id"
          :aria-label="words.method(m)"
        />
        <BrandMark :way="wayOf(m)" />
        <span class="grow">
          <span class="d-block fw-semibold">{{ words.method(m) }}</span>
          <span class="d-block small text-body-secondary">{{ savedLine(m) }}</span>
        </span>
        <span class="small text-body-secondary text-nowrap">{{ feeTag(m) }}</span>
      </label>
      <label v-if="offersNew" class="bc-method" :class="{ on: choice === 0 }">
        <input v-model="choice" class="form-check-input flex-none m-0" type="radio" :value="0" :aria-label="newTitle" />
        <span class="bc-brand" aria-hidden="true"><i class="bi bi-credit-card"></i></span>
        <span class="grow">
          <span class="d-block fw-semibold">{{ newTitle }}</span>
          <span class="d-block small text-body-secondary">{{ newSub }}</span>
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
          <input :id="`${ids.when}-${d}`" v-model="day" class="form-check-input" type="radio" :value="d" />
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
      v-if="problem || saving.problem.value"
      class="alert alert-danger small d-flex gap-2 align-items-start mt-3 mb-0"
      role="alert"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ problem || saving.problem.value }}</div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalAutopay.cancel") }}
      </button>
      <button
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
