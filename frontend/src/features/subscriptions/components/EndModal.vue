<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { endSubscription, type EndWhen, type SubscriptionPage } from "@/features/subscriptions/api";
import { useSubscriptionAction } from "@/features/subscriptions/composables/useSubscriptionAction";
import { longDay } from "@/utils/dates";

// Ending a subscription, in the drawing's window: after its next run (chosen, as drawn), now, or on a day, which a field
// asks for once chosen; and whether to email contact that it has ended (ticked, as drawn). One with no next run to end
// after is offered now and a day. Under them, how to bill the customer again, after, as drawn, a line that the card,
// bank account or PayPal account autopay charges its invoices with stays saved for their other invoices, while it does:
// ending a subscription leaves the customer's autopay and saved methods as they are.
//
// One its customer cancelled ends by itself after the day it runs to, so End it now asks only to end it today
// (nowOnly), saying the day it would have run to.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage; contact: string; nowOnly?: boolean }>();
const emit = defineEmits<{ done: [page: SubscriptionPage] }>();
const { t } = useI18n();
const autopayWords = useAutopayWords();
const ids = { afterNext: useId(), now: useId(), on: useId(), day: useId(), email: useId() };

const nextOn = computed(() => props.sub.next[0]?.on ?? "");
const form = reactive<{ when: EndWhen; on: string; email: boolean }>({ when: "after_next", on: "", email: true });
const { busy, fieldError, formError, send, reset, closed } = useSubscriptionAction(
  open,
  ["when", "on"],
  (field) => (field === "on" ? form.on : field === "when" ? form.when : ""),
  (page) => emit("done", page),
);

watch(open, (now) => {
  if (now) {
    Object.assign(form, { when: nextOn.value && !props.nowOnly ? "after_next" : "now", on: "", email: true });
    reset();
  }
});
const title = computed(() => (props.nowOnly ? t("subscriptions.view.endNowTitle") : t("subscriptions.view.endTitle")));
const body = computed(() =>
  props.nowOnly && props.sub.cancelled
    ? t("subscriptions.view.endNowBody", { day: longDay(props.sub.cancelled.ends_on) })
    : t("subscriptions.view.endBody"),
);
const note = computed(() => {
  const m = props.sub.charges?.method;
  return m ? t("subscriptions.view.endNoteSaved", { method: autopayWords.method(m) }) : t("subscriptions.view.endNote");
});

function submit(): void {
  if (form.when === "on" && !form.on) {
    return;
  }
  void send(() =>
    endSubscription(props.sub.id, { when: form.when, on: form.when === "on" ? form.on : "", email: form.email }),
  );
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" @submit="submit" @closed="closed">
    <p>{{ body }}</p>
    <div v-if="!nowOnly" class="d-grid gap-2 mb-3">
      <div v-if="nextOn" class="form-check">
        <input
          :id="ids.afterNext"
          v-model="form.when"
          class="form-check-input"
          type="radio"
          name="end-when"
          value="after_next"
        />
        <label class="form-check-label" :for="ids.afterNext">{{
          t("subscriptions.view.endAfterNext", { date: longDay(nextOn) })
        }}</label>
      </div>
      <div class="form-check">
        <input :id="ids.now" v-model="form.when" class="form-check-input" type="radio" name="end-when" value="now" />
        <label class="form-check-label" :for="ids.now">{{ t("subscriptions.view.endNow") }}</label>
      </div>
      <div class="form-check">
        <input :id="ids.on" v-model="form.when" class="form-check-input" type="radio" name="end-when" value="on" />
        <label class="form-check-label" :for="ids.on">{{ t("subscriptions.view.endOn") }}</label>
      </div>
    </div>
    <div v-if="form.when === 'on'" class="mb-3">
      <label class="form-label" :for="ids.day">{{ t("subscriptions.view.endOnDay") }}</label>
      <input
        :id="ids.day"
        v-model="form.on"
        type="date"
        class="form-control"
        :class="{ 'is-invalid': fieldError('on') }"
        :min="sub.today"
        required
      />
      <div v-if="fieldError('on')" class="invalid-feedback">{{ fieldError("on") }}</div>
    </div>
    <div class="form-check">
      <input :id="ids.email" v-model="form.email" class="form-check-input" type="checkbox" />
      <label class="form-check-label" :for="ids.email">{{ t("subscriptions.view.endEmail", { contact }) }}</label>
    </div>
    <p v-if="!nowOnly" class="small text-body-secondary mt-3 mb-0">{{ note }}</p>
    <div v-if="formError || fieldError('when')" class="alert alert-danger mt-3 mb-0" role="alert">
      {{ formError || fieldError("when") }}
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("subscriptions.view.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="busy || (form.when === 'on' && !form.on)">
        {{ nowOnly ? t("subscriptions.view.endItNow") : t("subscriptions.view.endIt") }}
      </button>
    </template>
  </BaseModal>
</template>
