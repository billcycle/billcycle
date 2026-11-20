<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { agreeAutopay, turnOffAutopay, type Autopay, type ChargeOn } from "@/features/portal-autopay/api";
import AgreedWords from "@/features/portal-autopay/components/AgreedWords.vue";
import TurnOnModal from "@/features/portal-autopay/components/TurnOnModal.vue";
import { CHARGE_ONS, useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import type { PayPalBack } from "@/features/portal-methods/composables/useSavePayPal";
import { expired } from "@/features/portal-pay/saved";
import type { SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useBusinessStore } from "@/stores/business";

// The Autopay card beside a subscription's next invoice, as the drawing's portal-subscription has it. On: the method
// that pays each invoice; When it charges, the day each invoice is issued or its due date, which the customer chooses
// unless an Admin fixes one for everyone, said then in place of the choice, and which is agreed to as it is chosen, in
// the words that follow it; What you agreed to; Use another method, which is Payment methods; and Turn off autopay,
// which asks first (not drawn). Off: Turn on autopay, which opens Turning autopay on. Paused, waiting for another
// method once the one it charged went, its last try at an invoice was declined or the business keeps autopay from the one
// it charged (not drawn): which happened, naming the invoice that was declined, and Choose a method, which opens the same.
//
// A subscription that has ended, or that the customer cancelled, has nothing more for autopay to pay, as the drawing's
// cancelled one says, once what it sent is paid: while autopay is still to charge an invoice it sent (not drawn), which
// stays owed and is paid as usual, the card says what it will charge, to which method, on which day and for which
// invoice. One staff took off autopay (not drawn) says so, with no button, as only staff put it back: its invoices are
// emailed to pay, while autopay pays the others.
//
// Staff viewing the portal as the customer see the card as the customer would, with every button and choice off.
//
// A person whose role at the customer does not manage autopay (manage), as a bookkeeper's does not, sees where it
// stands and what it charges, with no button and no choice: the day it charges is said, as when an Admin fixes it, and
// Payment methods is named rather than linked, as it is not theirs to open. While Settings › Customer portal has autopay
// turned off, one who manages it sees the same, with no button and no choice, and a line under the card saying whom to
// write to instead: autopay that is on still charges as agreed.
//
// turnOn opens Turning autopay on as the card is shown, for an address that asks for it, while autopay is off and Turn
// on autopay could open it. payPalBack is the customer back from PayPal's page, having gone there to save a PayPal
// account from Turning autopay on, which asks after it.
const props = withDefaults(
  defineProps<{
    autopay: Autopay;
    sub: SubscriptionPage;
    viewing: boolean;
    business: string;
    turnOn?: boolean;
    payPalBack?: PayPalBack | null;
    manage?: boolean;
  }>(),
  { turnOn: false, payPalBack: null, manage: true },
);
const emit = defineEmits<{ changed: [a: Autopay] }>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot();
const { t } = useI18n();
const words = useAutopayWords();
const toasts = usePageToasts();
const ids = { when: useId() };

const a = computed(() => props.autopay);
const named = computed(() => (a.value.method ? words.method(a.value.method) : ""));
// excludedSub says a subscription off autopay is emailed to pay, and what autopay pays the others with: who emails it by
// name, once the business has one.
const excludedSub = computed(() => {
  const { business } = props;
  if (named.value) {
    return business
      ? t("portalAutopay.excludedSub", { business, method: named.value })
      : t("portalAutopay.excludedSubNoName", { method: named.value });
  }
  return business ? t("portalAutopay.excludedSubNone", { business }) : t("portalAutopay.excludedSubNoneNoName");
});
// pausedSub says why autopay waits: its last try at an invoice was declined, naming the invoice; the business keeps
// autopay from bank accounts or PayPal accounts, or the method can't pay the currency the customer is billed in; or the
// method it charged went, which may have been a PayPal account while autopay may charge one.
const pausedSub = computed(() => {
  if (a.value.gave_up) {
    return t("portalAutopay.pausedSubDeclined", { number: a.value.gave_up });
  }
  const by = a.value.left_out;
  if (by === "currency") {
    return t("portalAutopay.pausedSubCurrency");
  }
  if (by) {
    const { business } = props;
    return business
      ? t(`portalAutopay.pausedSubLeftOut.${by}`, { business })
      : t(`portalAutopay.pausedSubLeftOutNoName.${by}`);
  }
  return a.value.kinds.includes("paypal") ? t("portalAutopay.pausedSubPayPal") : t("portalAutopay.pausedSub");
});
const ended = computed(() => props.sub.status === "ended" || props.sub.cancelled !== null);
const owed = computed(() => (ended.value ? words.owed(a.value, props.sub, props.sub.today) : null));
const excluded = computed(() => a.value.status !== "off" && !props.sub.charge_itself);
const first = computed(() => props.sub.status === "scheduled");

// ---- when it charges, agreed to as it is chosen
const day = ref<ChargeOn>(a.value.charge_on);
watch(
  () => a.value.charge_on,
  (now) => (day.value = now),
);
// wordsOn are the words to agree to for the method autopay charges to be charged on day d. The server has them for every
// method autopay may charge; "" is that it has none, and neither day can be chosen then.
const wordsOn = (d: ChargeOn): string => (a.value.method && a.value.words[String(a.value.method.id)]?.[d]) || "";
const choosing = ref(false);
const problem = ref("");
async function choose(): Promise<void> {
  const m = a.value.method;
  const said = wordsOn(day.value);
  if (!m || !said || props.viewing || day.value === a.value.charge_on) {
    day.value = a.value.charge_on;
    return;
  }
  choosing.value = true;
  problem.value = "";
  try {
    const now = await agreeAutopay(m.id, { charge_on: day.value, words: said });
    toasts.success(t(`portalAutopay.dayChanged.${now.charge_on}`));
    tell("changed", now);
  } catch (e) {
    problem.value = whyNot(e);
    day.value = a.value.charge_on;
  } finally {
    choosing.value = false;
  }
}

// changes is whether the person may change autopay here: their role manages it (manage), and Settings › Customer portal
// lets customers turn it on and off.
const facts = useBusinessStore();
const changes = computed(() => props.manage && facts.portal.autopay);

// ---- turning it on, or choosing a method while it waits for one
// Something can be chosen: a new card or bank account, or a new PayPal account, while Settings › Customer portal lets
// customers save one; or one saved that has not run out.
const canTurnOn = computed(
  () =>
    !props.viewing &&
    changes.value &&
    ((facts.portal.save_methods && (a.value.ready || a.value.kinds.includes("paypal"))) ||
      a.value.methods.some((m) => !expired(m))),
);
const turning = ref(props.turnOn === true && a.value.status === "off" && !ended.value && canTurnOn.value);

// ---- turning it off, which asks first
const offOpen = ref(false);
const turningOff = ref(false);
async function turnOff(): Promise<void> {
  if (props.viewing || turningOff.value) {
    return;
  }
  turningOff.value = true;
  try {
    const now = await turnOffAutopay();
    offOpen.value = false;
    toasts.success(t("portalAutopay.turnedOff"));
    tell("changed", now);
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    turningOff.value = false;
  }
}
</script>

<template>
  <div class="card" data-test="autopay">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("portalAutopay.title") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <div v-if="owed" class="d-flex gap-2 align-items-start" data-test="owed">
        <i class="bi bi-check-circle-fill text-success flex-none mt-1" aria-hidden="true"></i>
        <div class="min-w-0">
          <div class="fw-semibold">{{ t("portalAutopay.owed") }}</div>
          <div class="small text-body-secondary">
            {{
              owed.fee
                ? t(owed.paypal ? "portalAutopay.owedSubPayPalFee" : "portalAutopay.owedSubFee", { ...owed })
                : t("portalAutopay.owedSub", { ...owed })
            }}
          </div>
        </div>
      </div>
      <div v-else-if="ended" class="d-flex gap-2 align-items-start">
        <i class="bi bi-dash-circle text-body-secondary flex-none mt-1" aria-hidden="true"></i>
        <div class="min-w-0">
          <div class="fw-semibold">{{ t("portalAutopay.done") }}</div>
          <I18nT
            v-if="a.status === 'on' && named"
            keypath="portalAutopay.doneSub"
            tag="div"
            class="small text-body-secondary"
            scope="global"
          >
            <template #method>{{ named }}</template>
            <template #methods>
              <RouterLink v-if="manage" :to="{ name: 'portal-methods' }">{{ t("portal.methods") }}</RouterLink>
              <template v-else>{{ t("portal.methods") }}</template>
            </template>
          </I18nT>
        </div>
      </div>
      <div v-else-if="excluded" class="d-flex gap-2 align-items-start">
        <i class="bi bi-dash-circle text-body-secondary flex-none mt-1" aria-hidden="true"></i>
        <div class="min-w-0">
          <div class="fw-semibold">{{ t("portalAutopay.excluded") }}</div>
          <div class="small text-body-secondary">
            {{ excludedSub }}
          </div>
        </div>
      </div>
      <template v-else-if="a.status === 'on' && a.method">
        <div class="d-flex gap-2 align-items-start">
          <i class="bi bi-check-circle-fill text-success flex-none mt-1" aria-hidden="true"></i>
          <div class="min-w-0">
            <div class="fw-semibold">{{ t("portalAutopay.on") }}</div>
            <div class="small text-body-secondary">{{ t("portalAutopay.onSub", { method: named }) }}</div>
          </div>
        </div>
        <fieldset class="mt-3" :aria-describedby="a.fixed || !changes ? ids.when : undefined">
          <legend class="fs-6 small fw-semibold mb-2">{{ t("portalAutopay.when") }}</legend>
          <p v-if="a.fixed || !changes" :id="ids.when" class="small mb-0">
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
                :disabled="viewing || choosing || !wordsOn(d)"
                @change="choose"
              />
              <label class="form-check-label" :for="`${ids.when}-${d}`">
                {{ words.choice(d, sub.next, first, sub.today).label
                }}<span v-if="sub.next" class="text-body-secondary">
                  · {{ words.choice(d, sub.next, first, sub.today).when }}</span
                >
              </label>
            </div>
          </div>
        </fieldset>
        <div v-if="problem" class="alert alert-danger small d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ problem }}</div>
        </div>
        <div v-if="a.agreement" class="border rounded-3 bg-body-tertiary p-3 mt-3 small" data-test="agreed">
          <div class="fw-semibold mb-1">{{ t("portalAutopay.agreed") }}</div>
          <AgreedWords :words="a.agreement.words" />
        </div>
        <div v-if="changes" class="d-flex flex-wrap gap-2 mt-3">
          <RouterLink v-if="!viewing" :to="{ name: 'portal-methods' }" class="btn btn-outline-secondary btn-sm">{{
            t("portalAutopay.another")
          }}</RouterLink>
          <button v-else type="button" class="btn btn-outline-secondary btn-sm" disabled>
            {{ t("portalAutopay.another") }}
          </button>
          <button type="button" class="btn btn-outline-danger btn-sm" :disabled="viewing" @click="offOpen = true">
            {{ t("portalAutopay.turnOff") }}
          </button>
        </div>
      </template>
      <template v-else-if="a.status === 'paused'">
        <div class="d-flex gap-2 align-items-start">
          <i class="bi bi-exclamation-triangle-fill text-warning flex-none mt-1" aria-hidden="true"></i>
          <div class="min-w-0">
            <div class="fw-semibold">{{ t("portalAutopay.paused") }}</div>
            <div class="small text-body-secondary">{{ pausedSub }}</div>
          </div>
        </div>
        <div v-if="changes" class="d-flex flex-wrap gap-2 mt-3">
          <button type="button" class="btn btn-primary btn-sm" :disabled="viewing" @click="turning = true">
            {{ t("portalAutopay.choose") }}
          </button>
          <button type="button" class="btn btn-outline-danger btn-sm" :disabled="viewing" @click="offOpen = true">
            {{ t("portalAutopay.turnOff") }}
          </button>
        </div>
      </template>
      <template v-else>
        <div class="d-flex gap-2 align-items-start" :class="{ 'mb-3': changes }">
          <i class="bi bi-dash-circle text-body-secondary flex-none mt-1" aria-hidden="true"></i>
          <div class="min-w-0">
            <div class="fw-semibold">{{ t("portalAutopay.off") }}</div>
            <div class="small text-body-secondary">{{ t("portalAutopay.offSub") }}</div>
          </div>
        </div>
        <button
          v-if="changes"
          type="button"
          class="btn btn-primary w-100"
          :disabled="!canTurnOn"
          @click="turning = true"
        >
          {{ t("portalAutopay.turnOn") }}
        </button>
      </template>
      <PortalTurnedOff v-if="manage && !facts.portal.autopay && !ended" what="autopay" class="mt-3" />
    </div>
  </div>
  <TurnOnModal
    v-if="!ended && changes"
    v-model:open="turning"
    :autopay="a"
    :sub="sub"
    :business="business"
    :back="payPalBack ?? null"
    @changed="(now) => tell('changed', now)"
  />
  <BaseModal v-model:open="offOpen" :title="t('portalAutopay.offTitle')" size="sm" @submit="turnOff">
    <p class="mb-0">
      {{ named ? t("portalAutopay.offSays", { method: named }) : t("portalAutopay.offSaysNone") }}
    </p>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalAutopay.keep") }}
      </button>
      <button type="submit" class="btn btn-danger d-inline-flex align-items-center gap-2" :disabled="turningOff">
        <template v-if="turningOff">
          <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("portalAutopay.turningOff") }}
        </template>
        <template v-else>{{ t("portalAutopay.turnOff") }}</template>
      </button>
    </template>
  </BaseModal>
</template>
