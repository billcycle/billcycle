<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { isRefusal } from "@/api/http";
import { useAction } from "@/composables/useAction";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import type { Customer } from "@/features/customers/api";
import { enterCode, sendCode, type StaffAutopay } from "@/features/payments/api";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { longDay, timeOfDay } from "@/utils/dates";
import { money } from "@/utils/money";
import { typedPlain } from "@/utils/numbers";

// Turning a customer's autopay on with a support code, as the drawing's two windows have it, in one. The first, Turn on
// autopay with a support code, says what the code is for and where it goes, and what autopay would then charge: the
// subscriptions it pays, the card or bank account, what is charged with the card fee, the day, and the first charge.
// Send the code emails it to the account owner, and the window becomes the second, Enter the support code, which it
// opens as while a code sent still works: when it went and until when it works, Send a new code, the field the code
// read back is typed in, the same facts, and what a wrong code does. Turn on autopay turns it on; the window closes, and
// only then says so, handing autopay as it left it to the page (done). A code sent hands it over too (sent), for the
// page to say it is waiting, and the trail to have it.
//
// A wrong code is said under the field, with the tries left; one that no longer works is said above it, beside Send a
// new code. Each time it opens, it starts afresh.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ customer: Customer; autopay: StaffAutopay }>();
const emit = defineEmits<{ sent: [autopay: StaffAutopay]; done: [autopay: StaffAutopay] }>();
const tell = useLateEmit(emit);
const { t, locale } = useI18n();
const toasts = usePageToasts();
const words = useAutopayWords();
const whyNot = useWhyNot(open);
const subscriptionWords = useSubscriptionWords();
const ids = { code: useId(), help: useId(), wrong: useId() };
const field = useTemplateRef<HTMLInputElement>("field");
const { handOn, closed } = useHandOn(open, (autopay: StaffAutopay) => {
  toasts.success(
    t("customers.code.done", { name: props.customer.name }),
    t("customers.code.doneMore", { contact: autopay.contact }),
  );
  tell("done", autopay);
});

// The autopay the window goes by: the page's as it opens, and as each code sent leaves it.
const now = ref<StaffAutopay>(props.autopay);
const typed = ref("");
const wrong = ref("");

watch(open, (opening) => {
  if (opening) {
    now.value = props.autopay;
    typed.value = "";
    wrong.value = "";
    send.error.value = "";
    enter.error.value = "";
  }
});

const code = computed(() => now.value.code);
const offer = computed(() => now.value.by_code);
const who = computed(() => words.who(props.customer.contact, props.customer.name));

const send = useAction(
  async () => {
    const resending = code.value !== null;
    const a = await sendCode(props.customer.slug);
    now.value = a;
    typed.value = "";
    wrong.value = "";
    enter.error.value = "";
    tell("sent", a);
    if (resending) {
      toasts.success(t("customers.code.resent", { to: a.code?.sent_to ?? "" }));
    }
    await nextTick();
    field.value?.focus();
  },
  { seen: open },
);

const enter = useAction(
  async () => {
    wrong.value = "";
    try {
      handOn(await enterCode(props.customer.slug, typedPlain(typed.value)));
    } catch (e) {
      if (isRefusal(e, "support_code_wrong")) {
        wrong.value = whyNot(e);
        return;
      }
      throw e;
    }
  },
  { seen: open },
);

// The facts both windows show: what it pays, with what, what is charged, when, and the first charge.
const pays = computed(() =>
  now.value.subscriptions.map((s) =>
    t("customers.code.paysOne", { name: s.name, amount: subscriptionWords.amountPer(s.amount, s.currency, s) }),
  ),
);
const charged = computed(() => {
  const next = offer.value?.next;
  if (!next) {
    return t("customers.code.noneDue");
  }
  const amount = money(next.amount, next.currency, locale.value);
  if (next.fee <= 0) {
    return amount;
  }
  // A PayPal account adds PayPal's fee, as a card adds the card fee.
  return offer.value?.method.method === "paypal"
    ? t("customers.code.chargedPayPalFee", { amount })
    : t("customers.code.chargedFee", { amount });
});
const facts = computed(() => {
  const o = offer.value;
  if (!o) {
    return [];
  }
  return [
    { label: t("customers.code.pays"), values: pays.value.length > 0 ? pays.value : [t("customers.code.paysNone")] },
    { label: t("customers.code.with"), values: [t("customers.code.withSaved", { method: words.method(o.method) })] },
    { label: t("customers.code.charged"), values: [charged.value] },
    { label: t("customers.code.when"), values: [words.dayStart(o.charge_on, o.fixed, t("customers.code.their"))] },
    { label: t("customers.code.first"), values: [o.next ? longDay(o.next.on) : t("customers.code.noneDue")] },
  ];
});

const error = computed(() => send.error.value || enter.error.value);
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="code ? t('customers.code.enterTitle') : t('customers.code.sendTitle')"
    @submit="code ? enter.run() : send.run()"
    @shown="field?.focus()"
    @closed="closed"
  >
    <template v-if="!code">
      <p>
        {{
          t("customers.code.intro", {
            contact: autopay.contact,
            whose: words.whose(customer.contact, customer.name),
          })
        }}
      </p>
      <ol class="list-unstyled d-grid gap-3 mb-3">
        <li class="d-flex gap-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-envelope"></i></span>
          <I18nT keypath="customers.code.emails" tag="span" class="small pt-1" scope="global">
            <template #to>
              <b class="text-break">{{ offer?.send_to ?? "" }}</b>
            </template>
          </I18nT>
        </li>
        <li class="d-flex gap-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-telephone"></i></span>
          <span class="small pt-1">{{ t("customers.code.reads", { who }) }}</span>
        </li>
        <li class="d-flex gap-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-shield-check"></i></span>
          <span class="small pt-1">{{ t("customers.code.enters", { who }) }}</span>
        </li>
      </ol>
    </template>
    <template v-else>
      <div class="alert alert-info d-flex gap-2 align-items-start" role="status">
        <i class="bi bi-envelope-check flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <I18nT keypath="customers.code.sent" tag="span" scope="global">
            <template #to>
              <b class="text-break">{{ code.sent_to }}</b>
            </template>
            <template #at>{{ timeOfDay(code.sent_at) }}</template>
            <template #until>{{ timeOfDay(code.until) }}</template>
          </I18nT>
          <div class="mt-2">
            <button
              type="button"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
              :disabled="send.busy.value"
              @click="send.run()"
            >
              <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ t("customers.code.sendNew") }}
            </button>
          </div>
        </div>
      </div>
      <label :for="ids.code" class="form-label">{{ t("customers.code.label") }}</label>
      <input
        :id="ids.code"
        ref="field"
        v-model="typed"
        class="form-control form-control-lg bc-admin-code"
        :class="{ 'is-invalid': wrong }"
        inputmode="numeric"
        autocomplete="one-time-code"
        maxlength="7"
        required
        :aria-describedby="wrong ? `${ids.wrong} ${ids.help}` : ids.help"
      />
      <div v-if="wrong" :id="ids.wrong" class="invalid-feedback">{{ wrong }}</div>
      <div :id="ids.help" class="form-text">{{ t("customers.code.help", { who }) }}</div>
    </template>
    <div class="border rounded-3 px-3 py-1 mt-3">
      <div v-for="f in facts" :key="f.label" class="bc-row-line">
        <span class="text-body-secondary">{{ f.label }}</span>
        <span class="text-end">
          <template v-for="(v, i) in f.values" :key="i"><br v-if="i > 0" />{{ v }}</template>
        </span>
      </div>
    </div>
    <ul v-if="code" class="small text-body-secondary ps-3 mt-3 mb-0">
      <li>{{ t("customers.code.tries") }}</li>
      <li>{{ t("customers.code.stops") }}</li>
      <li>{{ t("customers.code.nothing") }}</li>
    </ul>
    <p v-else class="small text-body-secondary mt-3 mb-0">{{ t("customers.code.logs") }}</p>
    <div v-if="error" class="alert alert-danger mt-3 mb-0" role="alert">{{ error }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("customers.code.cancel") }}
      </button>
      <button
        v-if="code"
        type="submit"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="enter.busy.value || send.busy.value"
      >
        <i class="bi bi-check2" aria-hidden="true"></i>{{ t("customers.code.turnOnAutopay") }}
      </button>
      <button
        v-else
        type="submit"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="send.busy.value"
      >
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("customers.code.send") }}
      </button>
    </template>
  </BaseModal>
</template>
