<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import StatusBadge from "@/components/StatusBadge.vue";
import type { PaidBy } from "@/features/invoices/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { dayAndYear } from "@/utils/dates";

// The payments towards an invoice, the first first, as the drawing's Payments card lists them: each with its way's
// mark, how much of it went to this invoice, with the processing fee on top of one paid online that paid this invoice
// alone beside it, small and grey ("$950.00 + $28.50 card fee", or "+ $21.00 PayPal fee" for one paid with PayPal, as
// the drawing words each provider's), the day it came in, how it came and who recorded it, that it
// was paid online, who charged the customer's saved card or bank account with it, or that autopay did, and where it
// stands. What of a payment's account credit paid it is listed apart, on the day it was applied, by whom: a payment can
// pay an invoice both as it came in and, later, from what it left over, so each is keyed by its place. What a credit
// note's credit paid is listed the same way, marked as a credit note is in the rail, without a status, which a credit
// note's share does not have.
// How much is the link to the payment's or credit note's own page; a screen reader hears its number too. With none yet it says so, and
// on an invoice still owed, for a role that may record one (recording), offers to record one, as the drawing does: and
// to charge the customer's saved card or bank account, named by charging, when there is one to charge, which every role
// that may record may; or to send a reminder, which is the button above it.
defineProps<{ payments: PaidBy[]; currency: string; recording: boolean; charging: string }>();
const emit = defineEmits<{ record: []; charge: [] }>();
const { t } = useI18n();
const words = usePaymentWords();
</script>

<template>
  <ul v-if="payments.length > 0" class="list-group list-group-flush">
    <li v-for="(p, i) in payments" :key="`${p.number}:${i}`" class="list-group-item d-flex align-items-center gap-3">
      <span v-if="p.credit_note" class="bc-brand" aria-hidden="true"><i class="bi bi-file-earmark-minus"></i></span>
      <BrandMark v-else :way="p" />
      <div class="flex-grow-1 min-w-0">
        <div>
          <RouterLink
            :to="{ name: p.credit_note ? 'admin-credit-note' : 'admin-payment', params: { number: p.number } }"
            class="fw-semibold link-body-emphasis text-decoration-none"
            >{{ words.amount(p.amount, currency) }}<span class="visually-hidden"> · {{ p.number }}</span></RouterLink
          >
          <span v-if="p.fee > 0" class="small text-body-secondary">{{
            " " +
            t(p.method === "paypal" ? "invoices.view.plusPayPalFee" : "invoices.view.plusFee", {
              fee: words.amount(p.fee, currency),
            })
          }}</span>
        </div>
        <div class="small text-body-secondary">
          {{
            p.from_credit
              ? t("invoices.view.paymentLineCredit", {
                  date: dayAndYear(p.applied_on),
                  payment: p.number,
                  who: p.applied_by,
                })
              : t(
                  p.autopay
                    ? "invoices.view.paymentLineAutopay"
                    : p.provider
                      ? p.recorded_by
                        ? "invoices.view.paymentLineCharged"
                        : "invoices.view.paymentLineOnline"
                      : "invoices.view.paymentLine",
                  { date: dayAndYear(p.received_on), how: words.how(p), who: p.recorded_by },
                )
          }}
        </div>
      </div>
      <StatusBadge v-if="!p.credit_note" v-bind="words.badge(p.status)">{{ words.status(p.status) }}</StatusBadge>
    </li>
  </ul>
  <I18nT
    v-else-if="recording"
    :keypath="charging ? 'invoices.view.noPaymentsCharge' : 'invoices.view.noPaymentsRecord'"
    tag="p"
    class="text-body-secondary small m-0 p-3"
    scope="global"
  >
    <template #record
      ><button type="button" class="btn btn-link btn-sm p-0 border-0 align-baseline" @click="emit('record')">
        {{ t("invoices.view.recordOne") }}
      </button></template
    >
    <template #charge
      ><button type="button" class="btn btn-link btn-sm p-0 border-0 align-baseline" @click="emit('charge')">
        {{ charging }}
      </button></template
    >
  </I18nT>
  <p v-else class="text-body-secondary small m-0 p-3">{{ t("invoices.view.noPayments") }}</p>
</template>
