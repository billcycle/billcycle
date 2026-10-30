<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import type { Autopay } from "@/features/portal-autopay/api";
import { useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import { cancelSubscription, type SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { calendarDay, longDay, monthName } from "@/utils/dates";
import { money } from "@/utils/money";

// Cancelling a subscription, in the drawing's window: that it runs to the end of the period paid for, then ends; then
// what that means, a line each: the services carry on until the day it runs to; the next invoice is not sent; autopay
// stops charging for it, while it charges it; and the business is told, the customer emailed, and it can be kept until
// then. Why is asked, and may be left out. Keep my subscription closes the window, and Cancel my subscription cancels
// it; the page as it left it is handed on once the window has gone.
//
// While autopay is still to charge an invoice the subscription sent (not drawn), which stays owed and is paid as usual
// once it is cancelled, the line about autopay says that one last charge, what it comes to, on which day and for which
// invoice, in the drawn line's form, in place of no more charges.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage; autopay: Autopay | null; business: string; paid: boolean }>();
const emit = defineEmits<{ done: [page: SubscriptionPage] }>();
const { t, locale } = useI18n();
const words = useSubscriptionWords();
const autopayWords = useAutopayWords();
const ids = { why: useId(), help: useId() };

const reason = ref("");
const busy = ref(false);
const problem = ref("");
let page: SubscriptionPage | null = null;

watch(open, (now) => {
  if (now) {
    reason.value = "";
    problem.value = "";
    page = null;
  }
});

const ends = computed(() => props.sub.cancel_ends ?? props.sub.today);
const next = computed(() => props.sub.next);
// charged is the method autopay stops charging for it, while it charges it; owed is the charge it still makes.
const charged = computed(() => {
  const a = props.autopay;
  return a?.status === "on" && a.method && props.sub.charge_itself ? autopayWords.method(a.method) : "";
});
const owed = computed(() => autopayWords.owed(props.autopay, props.sub, props.sub.today));

async function submit(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  problem.value = "";
  try {
    page = await cancelSubscription(props.sub.id, reason.value.trim());
    if (open.value) {
      open.value = false;
    } else {
      // Closed while it was being cancelled: it was cancelled all the same, and the page says so now, with what keeps it.
      closed();
    }
  } catch (e) {
    problem.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (page) {
    emit("done", page);
    page = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('portalSubscriptions.cancelTitle', { name: sub.name })"
    @submit="submit"
    @closed="closed"
  >
    <p>
      {{
        paid
          ? t("portalSubscriptions.cancelRunsPaid", { period: words.period(sub) })
          : t("portalSubscriptions.cancelRunsBilled", { period: words.period(sub) })
      }}
    </p>
    <ul class="list-unstyled d-grid gap-2 small mb-4">
      <li class="d-flex gap-2">
        <i class="bi bi-calendar-check flex-none mt-1 text-primary" aria-hidden="true"></i>
        <I18nT keypath="portalSubscriptions.carriesOn" tag="span" scope="global">
          <template #day
            ><b>{{ longDay(ends) }}</b></template
          >
        </I18nT>
      </li>
      <li v-if="next" class="d-flex gap-2">
        <i class="bi bi-receipt flex-none mt-1 text-primary" aria-hidden="true"></i>
        <span>{{
          t("portalSubscriptions.noMoreInvoices", {
            month: monthName(next.on),
            amount: money(next.total, sub.currency, locale),
            day: calendarDay(next.on),
          })
        }}</span>
      </li>
      <li v-if="owed" class="d-flex gap-2" data-test="owed">
        <i class="bi bi-credit-card flex-none mt-1 text-primary" aria-hidden="true"></i>
        <span>{{
          owed.fee
            ? t(owed.paypal ? "portalSubscriptions.lastChargePayPalFee" : "portalSubscriptions.lastChargeFee", {
                ...owed,
              })
            : t("portalSubscriptions.lastCharge", { ...owed })
        }}</span>
      </li>
      <li v-else-if="charged" class="d-flex gap-2">
        <i class="bi bi-credit-card flex-none mt-1 text-primary" aria-hidden="true"></i>
        <span>{{ t("portalSubscriptions.noMoreCharges", { method: charged }) }}</span>
      </li>
      <li class="d-flex gap-2">
        <i class="bi bi-envelope flex-none mt-1 text-primary" aria-hidden="true"></i>
        <span>{{
          business
            ? t("portalSubscriptions.youAreTold", { business, day: calendarDay(ends) })
            : t("portalSubscriptions.youAreToldNoName", { day: calendarDay(ends) })
        }}</span>
      </li>
    </ul>
    <div class="mb-0">
      <label class="form-label" :for="ids.why"
        >{{ t("portalSubscriptions.why") }}
        <span class="text-body-secondary fw-normal">{{ t("portalSubscriptions.optional") }}</span></label
      >
      <textarea
        :id="ids.why"
        v-model="reason"
        class="form-control"
        rows="3"
        maxlength="500"
        :placeholder="t('portalSubscriptions.whyPlaceholder')"
        :aria-describedby="business ? ids.help : undefined"
      ></textarea>
      <div v-if="business" :id="ids.help" class="form-text">{{ t("portalSubscriptions.whyHelp", { business }) }}</div>
    </div>
    <div v-if="problem" class="alert alert-danger mt-3 mb-0" role="alert">{{ problem }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalSubscriptions.keep") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="busy">{{ t("portalSubscriptions.cancelIt") }}</button>
    </template>
  </BaseModal>
</template>
