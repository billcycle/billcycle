<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { charge, type Charged, type Kept, type KeptMethod } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { expiry, kindsOf, wayOf } from "@/features/portal-pay/saved";
import { cardFee, feeTerms, payPalFee } from "@/utils/fees";
import { money } from "@/utils/money";

// Charging a customer's saved card, bank account or PayPal account for all that an invoice still owes, in the
// drawing's window over it: why it may be charged, and only with the customer's agreement; what the invoice owes, the
// fee on top for a card or a PayPal account ("PayPal processing fee, 3.5%"), and what is charged now; and the tick that
// the customer agreed, which the button waits for. A bank account has no fee, and its payment takes days to clear,
// which the window says. With several saved, one is chosen, the first unless another is.
//
// A card the bank declined is said plainly, as the portal says it, by the payment provider's code, and so is a PayPal
// account PayPal declined; the window stays open for another to be chosen, or for it to be closed. A bank or PayPal
// that wants the customer to approve the payment wants them there, which a charge cannot be, so they are pointed to
// the portal. What else the server refuses (the invoice paid meanwhile, the card taken off) is said in its words. Once
// charged, the window closes, and only then says so (charged), with what the charge made and what it was made to.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  number: string;
  // Who saved them, by name.
  customer: string;
  // What the invoice still asks for, in minor units of currency: its balance, less what bank payments still clearing
  // bring it.
  payable: number;
  currency: string;
  // The customer's saved cards, bank accounts and PayPal account as staff see them, with the fees and whom to ask.
  kept: Kept;
  // Those it can charge: offered by Settings › Payments, through a provider taking payments, a card not expired. Never
  // empty while it is open.
  methods: KeptMethod[];
}>();
const emit = defineEmits<{ charged: [charged: Charged, method: KeptMethod] }>();
const { t, te, locale } = useI18n();
const words = usePaymentWords();
const ids = { which: useId(), agreed: useId(), agreedHelp: useId() };

const chosenID = ref(0);
const agreed = ref(false);
const busy = ref(false);
// What the bank said of the last charge, by the provider's code, and the kind it was made to; or what else the server
// refused it for.
const declined = ref<{ code: string; kind: string } | null>(null);
const problem = ref("");
let done: { charged: Charged; method: KeptMethod } | null = null;

const chosen = computed(() => props.methods.find((m) => m.id === chosenID.value) ?? props.methods[0] ?? null);
const named = (m: KeptMethod): string => words.how(wayOf(m));
const amount = (minor: number): string => money(minor, props.currency, locale.value);

// The kinds saved, as the title says them when there are several.
const title = computed(() =>
  props.methods.length === 1 && chosen.value
    ? t("payments.charge.title", { method: named(chosen.value) })
    : t(`payments.charge.titleSome.${kindsOf(props.methods)}`),
);
const saidSaved = computed(() =>
  props.methods.length === 1 && chosen.value
    ? t(`payments.charge.saved.${chosen.value.method}`, { customer: props.customer })
    : t("payments.charge.saved.some", { customer: props.customer }),
);
const label = (m: KeptMethod): string => {
  const date = expiry(m);
  return date ? t("payments.charge.expires", { method: named(m), date }) : named(m);
};

// A card and a PayPal account add the fee Settings › Payments sets for each, worked out as the server works it out, and
// named by whose it is; a bank account none.
const paidByPayPal = computed(() => chosen.value?.method === "paypal");
const fee = computed(() => {
  switch (chosen.value?.method) {
    case "card":
      return cardFee(props.kept.card_fee.percent, props.kept.card_fee.fixed, props.payable);
    case "paypal":
      return payPalFee(props.kept.paypal_fee.percent, props.kept.paypal_fee.fixed, props.payable);
    default:
      return 0;
  }
});
const feeLine = computed(() => {
  const { percent, fixed } = paidByPayPal.value ? props.kept.paypal_fee : props.kept.card_fee;
  return t(paidByPayPal.value ? "payments.view.payPalFee" : "payments.view.cardFee", {
    terms: feeTerms(percent, fixed, props.currency, locale.value),
  });
});
const total = computed(() => props.payable + fee.value);
// Why the tick matters, in the words of the provider that keeps the one chosen: PayPal keeps a PayPal account, and its
// development stand-in is no provider's.
const help = computed(() => {
  const provider = paidByPayPal.value ? (chosen.value?.provider ?? "") : props.kept.provider;
  return te(`payments.charge.agreedHelp.${provider}`)
    ? t(`payments.charge.agreedHelp.${provider}`)
    : t("payments.charge.agreedHelp.other");
});
const said = computed(() => {
  const code = declined.value?.code ?? "";
  const words =
    declined.value?.kind === "paypal" ? "payments.charge.declined.saidPayPal" : "payments.charge.declined.said";
  const key = te(`${words}.${code}`) ? `${words}.${code}` : "payments.charge.declined.said.card_declined";
  return t(key, { contact: props.kept.contact });
});

// Each time it opens, the window starts afresh: the first saved, not ticked, nothing said.
watch(open, (now) => {
  if (now) {
    chosenID.value = props.methods[0]?.id ?? 0;
    agreed.value = false;
    declined.value = null;
    problem.value = "";
    done = null;
  }
});
// Another chosen, what the bank said of the last is said no more.
watch(chosenID, () => {
  declined.value = null;
  problem.value = "";
});

async function submit(): Promise<void> {
  const m = chosen.value;
  if (busy.value || !agreed.value || !m) {
    return;
  }
  busy.value = true;
  declined.value = null;
  problem.value = "";
  try {
    done = { charged: await charge({ invoice: props.number, method: m.id, agreed: true }), method: m };
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the charge was being made, before there was anything to say: it was made all the same, and is
      // told of now, or the page would offer to charge it again.
      closed();
    }
  } catch (e) {
    if (isRefusal(e, "payment_failed")) {
      declined.value = { code: typeof e.details.code === "string" ? e.details.code : "", kind: m.method };
    } else {
      problem.value = errorMessage(e);
    }
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("charged", done.charged, done.method);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="submit" @closed="closed">
    <p>{{ saidSaved }}</p>
    <fieldset v-if="methods.length > 1" class="mb-3">
      <legend :id="ids.which" class="form-label fs-6">{{ t("payments.charge.which") }}</legend>
      <div v-for="m in methods" :key="m.id" class="form-check">
        <input
          :id="`${ids.which}-${m.id}`"
          v-model="chosenID"
          class="form-check-input"
          type="radio"
          :name="ids.which"
          :value="m.id"
        />
        <label class="form-check-label" :for="`${ids.which}-${m.id}`">{{ label(m) }}</label>
      </div>
    </fieldset>
    <div class="bc-row-line">
      <span class="text-body-secondary">{{ t("payments.charge.balance") }}</span><span class="text-end">{{
        amount(payable)
      }}</span>
    </div>
    <div v-if="fee > 0" class="bc-row-line">
      <span class="text-body-secondary">{{ feeLine }}</span><span class="text-end">{{ amount(fee) }}</span>
    </div>
    <div class="bc-row-line">
      <span class="text-body-secondary"
        ><b>{{ t("payments.charge.now") }}</b></span
      ><span class="text-end"
        ><b class="bc-money">{{ amount(total) }}</b></span
      >
    </div>
    <p v-if="chosen?.method === 'bank_account'" class="small text-body-secondary mt-2 mb-0">
      {{ t("payments.charge.clears") }}
    </p>
    <div class="mt-3">
      <div class="form-check">
        <input
          :id="ids.agreed"
          v-model="agreed"
          class="form-check-input"
          type="checkbox"
          :aria-describedby="ids.agreedHelp"
        />
        <label class="form-check-label" :for="ids.agreed">{{
          t("payments.charge.agreed", { contact: kept.contact })
        }}</label>
        <div :id="ids.agreedHelp" class="form-text mt-0">{{ help }}</div>
      </div>
    </div>
    <div v-if="declined" class="alert alert-danger mt-3 mb-0" role="alert">
      <b>{{ t(`payments.charge.declined.${declined.kind}`) }}</b> {{ said }}
    </div>
    <div v-else-if="problem" class="alert alert-danger mt-3 mb-0" role="alert">{{ problem }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("payments.charge.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="!agreed || busy || !chosen">
        {{ busy ? t("payments.charge.charging") : t("payments.charge.chargeAmount", { amount: amount(total) }) }}
      </button>
    </template>
  </BaseModal>
</template>
