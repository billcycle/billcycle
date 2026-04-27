<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import { useAction } from "@/composables/useAction";
import type { Customer } from "@/features/customers/api";
import TurnOffAutopayModal from "@/features/customers/components/TurnOffAutopayModal.vue";
import { type Kept, type KeptMethod, removeKept, type StaffAutopay } from "@/features/payments/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { expired, expiry, wayOf } from "@/features/portal-pay/saved";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useToastsStore } from "@/stores/toasts";

// A customer's Payment methods tab, as the drawing's cards have it. The first is the cards and bank accounts they saved
// in the portal, the newest first, each with its mark and its name ("Visa ••4242"), chipped Pays by autopay for the one
// autopay charges and Saved, not on autopay for the rest once their autopay has been read, and under them a card's
// expiry, who saved it and the payment provider that keeps it. A card that has run out is chipped Expired too, as
// nothing charges it any more. Staff never add one, as the card's line says; a role that may charge them (removable)
// may remove one, which takes it off the customer at the payment provider too, says so, and has the page read them
// again (removed). Staff may remove the one autopay charges, which the customer may not: autopay then waits for the
// customer to choose another, as the toast says, and the page reads autopay again too.
//
// The second is their autopay: on, with what it charges and how it was agreed to; paused, waiting for another method;
// or off, with how each invoice is paid instead. While it is on or paused, a role that may charge saved methods may
// turn it off, which a window asks first, and the page is handed autopay as it left it (autopay). The drawing's Ask
// for a method and Turn on with a support code join with the support code.
const props = defineProps<{ customer: Customer; kept: Kept; autopay: StaffAutopay | null; removable: boolean }>();
const emit = defineEmits<{ removed: []; autopay: [autopay: StaffAutopay] }>();
const { t, te, locale } = useI18n();
const words = usePaymentWords();
const autopayWords = useAutopayWords();
const subscriptionWords = useSubscriptionWords();
const toasts = useToastsStore();

const name = (m: KeptMethod): string => words.how(wayOf(m));
const provider = (): string => {
  const key = `customers.methods.providers.${props.kept.provider}`;
  return te(key) ? t(key) : props.kept.provider;
};
function line(m: KeptMethod): string {
  const said = { who: m.saved_by, provider: provider() };
  if (m.method === "bank_account") {
    return t("customers.methods.bankLine", said);
  }
  const until = expiry(m);
  if (!until) {
    return t("customers.methods.savedLine", said);
  }
  return t(expired(m) ? "customers.methods.expiredLine" : "customers.methods.cardLine", { ...said, expiry: until });
}

// charging is whether autopay charges m, which, removed, leaves autopay waiting for another.
const charging = (m: KeptMethod): boolean => props.autopay?.status === "on" && props.autopay.method?.id === m.id;

// The one being removed, which spins while it is, with every Remove off meanwhile.
const removing = ref<number | null>(null);
const remove = useAction(async (m: KeptMethod) => {
  const paused = charging(m);
  removing.value = m.id;
  try {
    await removeKept(props.customer.slug, m.id);
  } finally {
    removing.value = null;
  }
  toasts.success(
    paused
      ? t("customers.methods.removedAutopay", {
          method: name(m),
          who: autopayWords.who(props.customer.contact, props.customer.name),
        })
      : t("customers.methods.removed", { method: name(m) }),
  );
  emit("removed");
});

// What the Autopay card says, by where autopay stands, with whom a sentence calls the customer by once named.
const state = computed(() => {
  const a = props.autopay!;
  const c = props.customer;
  const who = autopayWords.who(c.contact, c.name);
  if (a.status === "on") {
    const charged = a.subscriptions.filter((s) => s.charges).map((s) => s.name);
    const said = {
      subscriptions: new Intl.ListFormat(locale.value, { type: "conjunction" }).format(charged),
      method: a.method ? autopayWords.method(a.method) : "",
      day: autopayWords.day(a.charge_on, a.fixed, autopayWords.whose(c.contact, c.name)),
    };
    const first =
      charged.length === 0
        ? t("customers.autopay.chargedNone", said)
        : charged.length === 1
          ? t("customers.autopay.chargedOne", said)
          : t("customers.autopay.chargedMany", said);
    const agreed = !a.agreement
      ? ""
      : a.agreement.how === "support_code"
        ? t("customers.autopay.agreedCode", { contact: a.agreement.agreed_by })
        : t("customers.autopay.agreedPortal", { contact: a.agreement.agreed_by });
    return {
      icon: "bi-check-circle-fill text-success",
      title: t("customers.autopay.isOn"),
      body: [first, agreed, t("customers.autopay.staffOff", { who })].filter(Boolean).join(" "),
    };
  }
  if (a.status === "paused") {
    return {
      icon: "bi-pause-circle-fill text-warning",
      title: t("customers.autopay.isPaused"),
      body: t("customers.autopay.pausedBody", { who }),
    };
  }
  const to = c.send_to[0] ?? c.email;
  const subs = a.subscriptions;
  const first =
    subs.length === 1
      ? t("customers.autopay.offOne", {
          subscription: subs[0]!.name,
          amount: subscriptionWords.amountPer(subs[0]!.amount, subs[0]!.currency, subs[0]!),
          to,
        })
      : subs.length > 1
        ? t("customers.autopay.offMany", { n: subs.length, to })
        : "";
  return {
    icon: "bi-dash-circle text-body-secondary",
    title: t("customers.autopay.isOff"),
    body: [first, t("customers.autopay.offTurnOn", { who })].filter(Boolean).join(" "),
  };
});
const turning = ref(false);
</script>

<template>
  <div class="d-grid gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("customers.paymentMethods") }}</h2>
          <p class="bc-sub">{{ t("customers.methods.sub") }}</p>
        </div>
      </div>
      <div v-if="remove.error.value" class="alert alert-danger m-3 mb-0" role="alert">{{ remove.error.value }}</div>
      <ul v-if="kept.saved.length > 0" class="list-group list-group-flush">
        <li v-for="m in kept.saved" :key="m.id" class="list-group-item d-flex flex-wrap align-items-center gap-3 py-3">
          <BrandMark :way="wayOf(m)" />
          <div class="flex-grow-1 min-w-0 bc-saved-line">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span class="fw-semibold">{{ name(m) }}</span>
              <template v-if="autopay">
                <BaseChip v-if="charging(m)" tone="success">{{ t("customers.autopay.paysChip") }}</BaseChip>
                <BaseChip v-else>{{ t("customers.autopay.savedChip") }}</BaseChip>
              </template>
              <BaseChip v-if="expired(m)" tone="danger" icon="exclamation-circle">{{
                t("customers.methods.expired")
              }}</BaseChip>
            </div>
            <div class="small text-body-secondary">{{ line(m) }}</div>
          </div>
          <button
            v-if="removable"
            type="button"
            class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
            :disabled="removing !== null"
            :aria-label="t('customers.methods.removeThis', { method: name(m) })"
            @click="remove.run(m)"
          >
            <span v-if="removing === m.id" class="spinner-border spinner-border-sm" aria-hidden="true"></span
            >{{ t("customers.methods.remove") }}
          </button>
        </li>
      </ul>
      <p v-else class="text-body-secondary small m-0 p-3">{{ t("customers.methods.none") }}</p>
    </div>
    <div v-if="autopay" class="card" data-test="autopay">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("customers.autopay.title") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <div class="d-flex flex-wrap align-items-start gap-3">
          <i class="bi fs-5 flex-none" :class="state.icon" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0 bc-saved-line">
            <div class="fw-semibold">{{ state.title }}</div>
            <p class="small text-body-secondary mb-0">{{ state.body }}</p>
          </div>
          <button
            v-if="removable && autopay.status !== 'off'"
            type="button"
            class="btn btn-sm btn-outline-secondary"
            @click="turning = true"
          >
            {{ t("customers.autopay.turnOff") }}
          </button>
        </div>
      </div>
    </div>
    <TurnOffAutopayModal
      v-if="autopay && removable"
      v-model:open="turning"
      :customer="customer"
      :autopay="autopay"
      @done="(a) => emit('autopay', a)"
    />
  </div>
</template>
